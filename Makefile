# Common tasks. Run `make help` to list them.
# On Windows, run make from Git Bash, or run the go commands shown here directly.

.DEFAULT_GOAL := help

# Load .env (if present) and pass its variables to the commands below.
-include .env
export

## help: list the targets
help:
	@grep -E '^## ' Makefile | sed 's/## //'

## run: start the server (needs a database: make db-up)
run:
	go run ./cmd/api

## watch: start the server and restart it whenever a .go or .sql file changes
watch:
	go run github.com/air-verse/air@latest

## build: compile into bin/
build:
	go build -o bin/ ./cmd/api

## test: unit tests only (no database needed)
test:
	TEST_DATABASE_URL= go test ./...

## itest: unit and integration tests against TEST_DATABASE_URL from .env
itest:
	go test -count=1 ./...

## check: format check, vet and tests, like CI
check:
	@test -z "$$(gofmt -l .)" || (echo "Run gofmt -w . on:"; gofmt -l .; exit 1)
	go vet ./...
	TEST_DATABASE_URL= go test ./...

## db-up: start PostgreSQL in Docker
db-up:
	docker compose up -d --wait db

## db-down: stop the containers (data is kept in a volume)
db-down:
	docker compose down

## db-shell: open psql in the database container
db-shell:
	docker compose exec db sh -c 'psql -U "$$POSTGRES_USER" "$$POSTGRES_DB"'

## clean: remove build output
clean:
	go clean
	rm -rf bin tmp

.PHONY: help run watch build test itest check db-up db-down db-shell clean
