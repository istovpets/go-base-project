package integration_test

import (
	"context"
	"log"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"base-project/internal/delivery/rest"
	"base-project/internal/infrastructure/repository"
	"base-project/internal/infrastructure/repository/postgres"
	"base-project/internal/infrastructure/repository/postgres/queries"
	"base-project/internal/usecase"

	"github.com/istovpets/pgxhelper/sqlsetpgxhelper"
	"github.com/istovpets/sqlset"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	pgcontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Test settings and timeouts.
const (
	runTimeout     = 30 * time.Second
	startupTimeout = 10 * time.Second
	connTimeout    = 5 * time.Second
	serverPort     = 9999
)

// Postgres container settings.
const (
	pgImage    = "postgres:16-alpine"
	pgUser     = "postgres"
	pgPassword = "postgres"
	pgDatabase = "testdb"
)

var (
	srv       *httptest.Server
	repo      repository.Repository
	dbConnStr string
	appBin    string
)

// TestMain sets up the test environment before running tests and tears it down afterward.
func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run orchestrates the setup and teardown of the test environment.
func run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()

	pg, err := initPostgresContainer(ctx)
	if err != nil {
		log.Printf("failed to start postgres container: %v", err)

		return 1
	}
	defer pg.Terminate(context.Background()) //nolint:errcheck // an error stopping the container after the tests does not affect their result

	dbConnStr, err = pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Printf("failed to get connection string: %v", err)

		return 1
	}

	binDir, err := os.MkdirTemp("", "app-bin-")
	if err != nil {
		log.Printf("failed to create directory for application binary: %v", err)

		return 1
	}
	defer os.RemoveAll(binDir)

	appBin, err = buildApp(ctx, binDir)
	if err != nil {
		log.Printf("failed to build application: %v", err)

		return 1
	}

	repo, err = initRepository(dbConnStr)
	if err != nil {
		log.Printf("failed to initialize repository: %v", err)

		return 1
	}
	defer repo.Close()

	srv = initApp(repo)
	defer srv.Close()

	return m.Run()
}

// initPostgresContainer starts a Postgres container for testing.
func initPostgresContainer(ctx context.Context) (*pgcontainer.PostgresContainer, error) {
	pg, err := pgcontainer.Run(ctx,
		pgImage,
		pgcontainer.WithDatabase(pgDatabase),
		pgcontainer.WithUsername(pgUser),
		pgcontainer.WithPassword(pgPassword),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(startupTimeout),
		),
	)
	if err != nil {
		return nil, err
	}

	return pg, nil
}

// initRepository initializes the database connection and applies migrations.
func initRepository(connStr string) (*postgres.Database, error) {
	sqlSet, err := sqlset.New(queries.QueriesFS)
	if err != nil {
		return nil, err
	}

	db := postgres.New(sqlsetpgxhelper.New(sqlSet))
	if err = db.Connect(connStr, connTimeout); err != nil {
		return nil, err
	}

	if err = applyMigrations(db.Pool()); err != nil {
		db.Close() // Ensure connection is closed on migration failure.

		return nil, err
	}

	return db, nil
}

// applyMigrations runs database migrations.
func applyMigrations(pool *pgxpool.Pool) error {
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	dir := filepath.Join(projectRoot(), "migrations", "postgres", "main")
	if err := goose.Up(db, dir); err != nil {
		return err
	}

	return nil
}

// buildApp builds the application binary into dir and returns its path.
func buildApp(ctx context.Context, dir string) (string, error) {
	bin := filepath.Join(dir, "app")

	cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd")
	cmd.Dir = projectRoot()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return "", err
	}

	return bin, nil
}

// initApp sets up the application's HTTP server for testing.
func initApp(repo repository.Repository) *httptest.Server {
	usacase := usecase.New(repo)
	rest := rest.New(serverPort, usacase)

	return httptest.NewServer(rest.Mux())
}

// projectRoot returns the project root: the nearest directory with go.mod above this file.
// The path is taken from runtime.Caller rather than the working directory, so it does not depend on where go test is run from.
func projectRoot() string {
	_, b, _, _ := runtime.Caller(0)
	dir := filepath.Dir(b)

	for range 10 {
		if dir == "/" || dir == "." {
			panic("project root not found")
		}

		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}

		dir = filepath.Dir(dir)
	}

	panic("project root not found")
}
