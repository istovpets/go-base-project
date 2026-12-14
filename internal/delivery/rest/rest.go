package rest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"base-project/internal/usecase"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-fuego/fuego"
)

type Rest struct {
	srv     *fuego.Server
	port    uint16
	stopCh  chan struct{}
	usecase *usecase.Usecase
	once    sync.Once
}

func New(port uint16, usecase *usecase.Usecase) *Rest {
	r := &Rest{
		port:    port,
		stopCh:  make(chan struct{}),
		usecase: usecase,
	}
	r.srv = fuego.NewServer(
		fuego.WithAddr(fmt.Sprintf(":%d", port)),
		fuego.WithEngineOptions(
			fuego.WithOpenAPIConfig(
				fuego.OpenAPIConfig{
					// fuego serves the spec at /swagger/openapi.json from memory, the file is not needed.
					// Without this option fuego writes doc/openapi.json to the current directory.
					DisableLocalSave: true,
					PrettyFormatJSON: true,
					// The server fuego adds by itself gets the URL "http://" + server address,
					// i.e. "http://:<port>" without a host, and Stoplight Elements cannot send requests.
					DisableDefaultServer: true,
				},
			),
			fuego.WithErrorHandler(errorHandler),
		),
	)

	// A relative URL is resolved against the URL the spec was loaded from, so
	// Stoplight Elements sends requests to the host and port the page was opened at.
	r.srv.OpenAPI.Description().Servers = openapi3.Servers{{URL: "/"}}

	fuego.Use(r.srv, recoverMiddleware())

	// Register handlers
	r.addHandlers()

	return r
}

// recover middleware
func recoverMiddleware() func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					slog.Error("panic recovered in handler",
						"panic", rec,
						"stack", string(debug.Stack()),
						"method", r.Method,
						"path", r.URL.Path,
					)

					http.Error(w, "Internal Server Error (panic recovered)", http.StatusInternalServerError)
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}

func (r *Rest) Mux() http.Handler {
	return r.srv.Mux
}

// Start/Stop

func (r *Rest) Start(cancel context.CancelCauseFunc) {
	ready := make(chan struct{})

	go func() {
		slog.Info("Starting HTTP server...")
		close(ready)

		err := r.srv.Run()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			cancel(err)
		}

		close(r.stopCh)
	}()

	<-ready // waiting for the goroutine to start
}

func (r *Rest) Stop() error {
	slog.Info("Stopping HTTP server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var err error

	r.once.Do(func() {
		err = r.srv.Shutdown(ctx)
	})
	<-r.stopCh

	return err
}

// Ping

func (r *Rest) Ping(ctx context.Context) error {
	const (
		pingTimeout    = 5 * time.Second
		requestTimeout = 200 * time.Millisecond
		retryTimeout   = 100 * time.Millisecond
	)

	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	client := http.Client{
		Timeout: requestTimeout,
	}

	// The server listens on all interfaces, so it also answers on loopback. r.srv.Addr does not
	// fit here: with the address ":9999" the URL "http://:9999/ping" has no host.
	url := fmt.Sprintf("http://127.0.0.1:%d/ping", r.port)

	for {
		// The error is not checked: NewRequestWithContext returns it only for an invalid method,
		// a nil context or an unparsable URL. The method here is a constant, the context is never nil
		// (context.WithTimeout would panic on nil earlier), and the URL is built from 127.0.0.1
		// and the port number, so it always parses.
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				return nil
			}

			err = fmt.Errorf("unexpected status code: %d", resp.StatusCode)
		}

		select {
		case <-ctx.Done():
			if err != nil {
				return err
			}

			return ctx.Err()
		case <-time.After(retryTimeout):
		}
	}
}
