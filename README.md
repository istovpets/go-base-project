# Go Base Project

This is a template project for creating web services in Go, based on the principles of Clean Architecture.

## Features

- **Clean Architecture**: The code is divided into layers for better maintainability and testability.
- **REST API**: A ready-to-use RESTful API server.
- **Configuration**: Configuration management using environment files (`.env`).
- **PostgreSQL**: Integration with a PostgreSQL database.
- **Migrations**: Database migration management.
- **Makefile**: Simplified project management using `make`.

## Project Structure

```
/
├───cmd/                    # Application entry point
├───internal/               # Internal application logic
│   ├───app/                # Application
│   ├───config/             # Configuration
│   ├───delivery/           # Delivery layer (REST, gRPC, etc.)
│   ├───domain/             # Domain entities and business logic
│   ├───infrastructure/     # Infrastructure layer (repositories, etc.)
│   └───usecase/            # Use cases layer
├───migrations/             # Database migrations
├───tests/                  # Tests
│   └───integration/        # Integration tests
├───.env.example            # Example environment file
├───go.mod                  # Go modules
└───Makefile                # Makefile for task automation
```

## Getting Started

### Prerequisites

- [Go](https://golang.org/)
- [Docker](https://www.docker.com/) (for the database)
- [make](https://www.gnu.org/software/make/)

### Installation

1.  **Clone the repository:**
    ```sh
    git clone <repository-url>
    cd go-base-project
    ```

2.  **Create a `.env` file:**
    Copy `.env.example` to `.env` and change the values if necessary.
    ```sh
    cp .env.example .env
    ```

3.  **Install dependencies:**
    ```sh
    go mod tidy
    ```

### Running

1.  **Start the database:**
    To run PostgreSQL in Docker, execute the command. This will create a `base-project-db` container with the `base_project` database, which will be available on port `5432`.
    ```sh
    docker run --name base-project-db -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=base_project -p 5432:5432 -d postgres
    ```

2.  **Apply migrations:**
    ```sh
    make migrate-up
    ```

3.  **Run the application:**
    ```sh
    go run ./cmd/main.go
    ```

The application will be available at `http://localhost:8080` (or the port specified in `.env`).

## Makefile Commands

The database started by `make db-up` keeps its data in the Docker volume `base_project_pgdata`. Earlier versions of the template kept the data in the `.pgdata` directory of the project: after updating, the database in the volume is empty, and the old `.pgdata` directory is no longer used and can be deleted.

- `make all`: Generates code, runs `go mod tidy`, formats the code, then runs all checks (`make validate`).
- `make lint`: Lints the code.
- `make fmt`: Formats the code.
- `make test`: Runs `go vet` and tests.
- `make build`: Builds all packages.
- `make vuln`: Checks the code and its dependencies for known vulnerabilities (govulncheck).
- `make generate`: Generates code.
- `make tidy`: Runs `go mod tidy`.
- `make check-fmt`: Checks that the code is formatted.
- `make check-tidy`: Checks that `go mod tidy` has nothing to change.
- `make check-generate`: Checks that the generated SQL query code is up to date.
- `make check-migrations`: Validates migrations.
- `make migrate-new`: Creates a new migration.
- `make migrate-up`: Applies migrations.
- `make db-up`: Starts the database container.
- `make db-wait`: Waits for the database to be ready.
- `make db-start`: Starts the database and applies migrations.
- `make db-down`: Stops and removes the database container.
- `make db-clean`: Stops and removes the database container and removes the data volume.
- `make dep-up`: Starts the dependencies (database).
- `make validate`: Runs all checks without changing files: formatting, `go mod tidy`, generated code, migrations, lint, build, tests and vulnerabilities.