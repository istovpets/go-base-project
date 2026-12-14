package integration_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// appTimeout limits the run time of the application process, so that a test does not hang
// if the application fails to start or stop. The test result does not depend on it.
const appTimeout = 30 * time.Second

// appProcess is a running application process and its output.
type appProcess struct {
	cmd     *exec.Cmd
	started chan struct{} // closed when "application started" appears in the log
	done    chan struct{} // closed when the output has been read to the end

	mu      sync.Mutex
	logs    []string
	scanErr error // output read error, for example a line that is too long
}

// startApp runs the built application binary with the given environment variables.
// The environment is set completely, so that variables of the machine running the tests do not affect the application.
func startApp(t *testing.T, env ...string) *appProcess {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), appTimeout)
	t.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, appBin)

	cmd.Env = append([]string{"LOG_LEVEL=debug"}, env...)

	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)

	cmd.Stderr = cmd.Stdout

	p := &appProcess{
		cmd:     cmd,
		started: make(chan struct{}),
		done:    make(chan struct{}),
	}

	require.NoError(t, cmd.Start())

	go p.readLogs(stdout)

	return p
}

func (p *appProcess) readLogs(r io.Reader) {
	defer close(p.done)

	var once sync.Once

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()

		p.mu.Lock()
		p.logs = append(p.logs, line)
		p.mu.Unlock()

		if strings.Contains(line, `"msg":"application started"`) {
			once.Do(func() { close(p.started) })
		}
	}

	p.mu.Lock()
	p.scanErr = scanner.Err()
	p.mu.Unlock()
}

// wait waits for the process to exit and returns the exit code and the whole output.
func (p *appProcess) wait(t *testing.T) (int, []string) {
	t.Helper()

	<-p.done // the output must be read before cmd.Wait: Wait closes the output pipe

	p.mu.Lock()
	scanErr := p.scanErr
	p.mu.Unlock()

	// If the output was not read to the end, the process may block writing to the pipe, and cmd.Wait would not return.
	require.NoError(t, scanErr, "failed to read process output")

	err := p.cmd.Wait()

	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		require.NoError(t, err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	return p.cmd.ProcessState.ExitCode(), p.logs
}

// waitStarted waits for the "application started" record in the log. If the process exits earlier,
// the test stops with the exit code and the application output.
func (p *appProcess) waitStarted(t *testing.T) {
	t.Helper()

	select {
	case <-p.started:
	case <-p.done:
		code, logs := p.wait(t)
		t.Fatalf("application exited before start with code %d, logs:\n%s", code, strings.Join(logs, "\n"))
	}
}

// hasLog reports whether the output has a record containing substr.
func hasLog(logs []string, substr string) bool {
	for _, line := range logs {
		if strings.Contains(line, substr) {
			return true
		}
	}

	return false
}

// hasLogSuffix reports whether the output has a record ending with suffix.
// It is needed for text logger records: they start with the date and time.
func hasLogSuffix(logs []string, suffix string) bool {
	for _, line := range logs {
		if strings.HasSuffix(line, suffix) {
			return true
		}
	}

	return false
}

// TestAppExitCodeConfigError checks that on a configuration error the application logs the error
// and exits with code 1 instead of crashing with an unrecovered panic.
// DB_CONN_STR is not set, and config.New always requires it, so the run always takes
// the configuration error path; the log record with the config.New error text confirms it.
// The JSON logger is configured from the loaded configuration, so this record is written by
// the default slog text logger, and the line starts with the date and time.
// The test fails on code where the panic from app.New happens before the panic handler is deferred:
// then there is no log record, the output contains "panic:", and the exit code is 2.
func TestAppExitCodeConfigError(t *testing.T) {
	p := startApp(t, "PORT=1")

	code, logs := p.wait(t)

	const wantLog = `ERROR failed to initialize application err="failed to load config: DB_CONN_STR must be set"`

	require.True(t, hasLogSuffix(logs, wantLog), "logs:\n%s", strings.Join(logs, "\n"))
	assert.False(t, hasLog(logs, "panic:"), "logs:\n%s", strings.Join(logs, "\n"))
	assert.Equal(t, 1, code, "logs:\n%s", strings.Join(logs, "\n"))
}

// TestAppExitCodeDatabaseUnavailable checks that the application exits with code 1
// if it cannot connect to the database at startup.
// Connecting to port 0 is always impossible, so the run always takes the Start error path;
// the "failed to start the application" log record confirms it.
// The test fails on code where main just returns after an error: the exit code is 0 then.
func TestAppExitCodeDatabaseUnavailable(t *testing.T) {
	p := startApp(t,
		"DB_CONN_STR=postgres://postgres:postgres@127.0.0.1:0/app?sslmode=disable",
		"PORT=1",
	)

	code, logs := p.wait(t)

	require.True(t, hasLog(logs, `"msg":"failed to start the application"`), "logs:\n%s", strings.Join(logs, "\n"))
	assert.Equal(t, 1, code, "logs:\n%s", strings.Join(logs, "\n"))
}

// TestAppExitCodeHTTPServerFailed checks that the application exits with code 1
// if the HTTP server fails to start.
// The test occupies the port on all machine addresses with its own socket before starting the application.
// A socket on all addresses conflicts with the application server on any OS (a socket only on 127.0.0.1
// would not stop the server on macOS and BSD with SO_REUSEADDR), so the application server never opens
// the port and the health check fails; the "failed to check health" log record confirms it.
// The test fails on code where main just returns after an error: the exit code is 0 then.
func TestAppExitCodeHTTPServerFailed(t *testing.T) {
	busy, port := listenTCP(t, ":0")
	defer busy.Close()

	p := startApp(t, "DB_CONN_STR="+dbConnStr, "PORT="+strconv.Itoa(port))

	code, logs := p.wait(t)

	require.True(t, hasLog(logs, `"msg":"failed to check health"`), "logs:\n%s", strings.Join(logs, "\n"))
	assert.Equal(t, 1, code, "logs:\n%s", strings.Join(logs, "\n"))
}

// TestAppExitCodeStopSignal checks that after SIGTERM the application exits with code 0
// and writes no ERROR level records to the log.
// The signal is sent only after the "application started" record, i.e. after the health check,
// so shutdown takes the signal wait path; the "application stopping..." record confirms it.
// The test fails on code where App.Wait treats the cancel cause from signal.NotifyContext as an error
// (for example, compares it with context.Canceled using != instead of errors.Is): then the log has
// ERROR "shutdown due to error", and the exit code is 1.
func TestAppExitCodeStopSignal(t *testing.T) {
	port := freePort(t)

	p := startApp(t, "DB_CONN_STR="+dbConnStr, "PORT="+strconv.Itoa(port))

	p.waitStarted(t)

	require.NoError(t, p.cmd.Process.Signal(syscall.SIGTERM))

	code, logs := p.wait(t)

	require.True(t, hasLog(logs, `"msg":"application stopping..."`), "logs:\n%s", strings.Join(logs, "\n"))
	assert.False(t, hasLog(logs, `"level":"ERROR"`), "logs:\n%s", strings.Join(logs, "\n"))
	assert.Equal(t, 0, code, "logs:\n%s", strings.Join(logs, "\n"))
}

// TestAppListensAllInterfaces checks that the application HTTP server answers /ping
// on a machine address other than loopback.
// The request is sent only after the "application started" record, i.e. after
// the server has opened the port; the request address is taken from the machine network interfaces
// and is not a loopback address (nonLoopbackIPv4 checks it).
// The test fails on code where the server listens only on 127.0.0.1: a connection to another
// machine address is refused.
func TestAppListensAllInterfaces(t *testing.T) {
	ip := nonLoopbackIPv4(t)
	port := freePort(t)

	p := startApp(t, "DB_CONN_STR="+dbConnStr, "PORT="+strconv.Itoa(port))

	p.waitStarted(t)

	defer func() {
		require.NoError(t, p.cmd.Process.Signal(syscall.SIGTERM))
		p.wait(t)
	}()

	url := "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(port)) + "/ping"

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)

	client := http.Client{Timeout: 5 * time.Second}

	resp, err := client.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestAppOpenAPIServerURL checks that the OpenAPI spec served by the application contains
// a single server with the relative URL "/". With this URL Stoplight Elements sends
// requests to the host and port the spec was loaded from.
// The spec is requested only after the "application started" record; the server fuego adds
// by itself is written to the spec in Server.setup before requests are accepted, so
// the response always contains the final servers section.
// The test fails on code where the fuego default server is enabled: its URL is built from
// the server address ":<port>", and servers contains {"description":"local server","url":"http://:<port>"}.
func TestAppOpenAPIServerURL(t *testing.T) {
	port := freePort(t)

	p := startApp(t, "DB_CONN_STR="+dbConnStr, "PORT="+strconv.Itoa(port))

	p.waitStarted(t)

	defer func() {
		require.NoError(t, p.cmd.Process.Signal(syscall.SIGTERM))
		p.wait(t)
	}()

	url := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/swagger/openapi.json"

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)

	client := http.Client{Timeout: 5 * time.Second}

	resp, err := client.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	var spec struct {
		Servers []map[string]any `json:"servers"`
	}

	require.NoError(t, json.NewDecoder(resp.Body).Decode(&spec))

	assert.Equal(t, []map[string]any{{"url": "/"}}, spec.Servers)
}

// nonLoopbackIPv4 returns the first IPv4 address of the machine network interfaces that is not
// a loopback address. If there is no such address, the test is skipped: there is nothing to check with.
func nonLoopbackIPv4(t *testing.T) net.IP {
	t.Helper()

	addrs, err := net.InterfaceAddrs()
	require.NoError(t, err)

	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}

		if ip := ipNet.IP.To4(); ip != nil && !ip.IsLoopback() {
			return ip
		}
	}

	t.Skip("no non-loopback IPv4 address on this machine")

	return nil
}

// freePort returns a port that the system has just assigned and released.
// The port is checked on all machine addresses, because the application listens on all network interfaces:
// a port free only on 127.0.0.1 may be in use on another address.
func freePort(t *testing.T) int {
	t.Helper()

	l, port := listenTCP(t, ":0")
	require.NoError(t, l.Close())

	return port
}

// listenTCP opens a listening socket on addr and returns the socket and the port number.
func listenTCP(t *testing.T, addr string) (net.Listener, int) {
	t.Helper()

	var lc net.ListenConfig

	l, err := lc.Listen(t.Context(), "tcp", addr)
	require.NoError(t, err)

	tcpAddr, ok := l.Addr().(*net.TCPAddr)
	require.True(t, ok, "unexpected address type %T", l.Addr())

	return l, tcpAddr.Port
}
