# Common variables
GOLANGCI_LINT_VERSION := 2.16.0
GOVULNCHECK_VERSION := 1.11.0
MIGRATIONS_DIR=./migrations/postgres/main
QUERIES_DIR := ./internal/infrastructure/repository/postgres/queries

# The goose version is taken from go.mod: integration tests apply migrations with
# the goose library of the same version. The command runs outside the project module (@version),
# because its database drivers are not in the project go.sum.
GOOSE_VERSION := $(shell go list -m -f '{{.Version}}' github.com/pressly/goose/v3)
GOOSE := go run github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)


# DB variables
DB_CONTAINER_NAME := local-postgres
DB_IMAGE := postgres:16-alpine

DB_USER := postgres
DB_PASSWORD := postgres
DB_NAME := base_project
DB_PORT := 6432

DB_URL := postgres://$(DB_USER):$(DB_PASSWORD)@localhost:$(DB_PORT)/$(DB_NAME)?sslmode=disable

DB_VOLUME := base_project_pgdata

# Lint

# The linter is built with the installed Go: a prebuilt binary built with an older Go
# cannot analyze code for a newer language version.
./bin/golangci-lint:
	mkdir -p ./bin
	GOBIN=$(PWD)/bin go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION)

.PHONY: lint
lint:
	$(MAKE) ./bin/golangci-lint
	./bin/golangci-lint run ./...

.PHONY: fmt
fmt:
	$(MAKE) ./bin/golangci-lint
	./bin/golangci-lint fmt ./...

.PHONY: test
test:
	go vet ./...
	go test -race ./...

.PHONY: build
build:
	go build ./...

.PHONY: vuln
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v$(GOVULNCHECK_VERSION) ./...

.PHONY: generate
generate:
	go generate ./...

.PHONY: tidy
tidy:
	go mod tidy

# Checks that do not change files

.PHONY: check-fmt
check-fmt:
	$(MAKE) ./bin/golangci-lint
	./bin/golangci-lint fmt --diff ./...

.PHONY: check-tidy
check-tidy:
	go mod tidy -diff

# sqlset-gen writes its arguments to the file header, so generation
# in a separate directory runs with the same arguments as in go:generate.
# The queries directory is copied entirely: sqlset-gen also reads SQL files from subdirectories.
# Only the go:generate directive of the queries package is checked; a check for a new directive
# must be added here.
.PHONY: check-generate
check-generate:
	rm -rf ./bin/check-generate
	mkdir -p ./bin/check-generate/queries
	go build -o ./bin/check-generate/sqlset-gen github.com/istovpets/sqlset/cmd/sqlset-gen
	cp -r $(QUERIES_DIR)/. ./bin/check-generate/queries/
	cd ./bin/check-generate/queries && ../sqlset-gen --dir=. --out=queries-gen.go --pkg=queries >/dev/null
	@diff -u $(QUERIES_DIR)/queries-gen.go ./bin/check-generate/queries/queries-gen.go \
		|| (echo "generated code is out of date: run make generate" && exit 1)

.PHONY: check-migrations
check-migrations:
	$(GOOSE) -dir $(MIGRATIONS_DIR) validate

# Migrations (goose)

.PHONY: migrate-new
migrate-new:
	$(GOOSE) -dir $(MIGRATIONS_DIR) create new sql

.PHONY: migrate-up
migrate-up:
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DB_URL)" up

# DB

.PHONY: db-up
db-up: db-down
	docker run -d \
		--name $(DB_CONTAINER_NAME) \
		-e POSTGRES_USER=$(DB_USER) \
		-e POSTGRES_PASSWORD=$(DB_PASSWORD) \
		-e POSTGRES_DB=$(DB_NAME) \
		-p $(DB_PORT):5432 \
		-v $(DB_VOLUME):/var/lib/postgresql/data \
		$(DB_IMAGE)

.PHONY: db-wait
db-wait:
	@echo "Waiting for postgres to be ready..."
	@until docker exec $(DB_CONTAINER_NAME) pg_isready -U $(DB_USER) >/dev/null 2>&1; do \
		sleep 1; \
	done

.PHONY: db-start
db-start: db-up db-wait migrate-up

.PHONY: db-down
db-down:
	docker stop $(DB_CONTAINER_NAME) || true
	docker rm $(DB_CONTAINER_NAME) || true

.PHONY: db-clean
db-clean: db-down
	docker volume rm $(DB_VOLUME) || true

# Shortcuts

.PHONY: dep-up
dep-up: db-start

# All checks; project files are not changed.
.PHONY: validate
validate: check-fmt check-tidy check-generate check-migrations lint build test vuln

# Preparing a commit: code generation, go mod tidy, formatting, then all checks.
.PHONY: all
all:
	@$(MAKE) generate tidy fmt validate \
		&& echo "make all: OK — no problems" \
		|| (echo "make all: FAILED — there are problems, see details above" && exit 1)
