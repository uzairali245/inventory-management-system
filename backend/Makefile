.DEFAULT_GOAL := help
SHELL := /bin/bash

-include .env
export

MIGRATIONS_DIR := db/migrations
GOBIN := $(shell go env GOPATH)/bin

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

.PHONY: tools
tools: ## Install dev tools (ginkgo, migrate, sqlc, swag, mockgen, golangci-lint)
	go install github.com/onsi/ginkgo/v2/ginkgo@latest
	go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
	go install github.com/swaggo/swag/cmd/swag@v1.16.4
	go install go.uber.org/mock/mockgen@latest
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

.PHONY: run
run: ## Run the API locally (needs Postgres: `make db-up`)
	go run ./cmd/api

.PHONY: build
build: ## Build the API binary into bin/
	CGO_ENABLED=0 go build -trimpath -o bin/api ./cmd/api

.PHONY: test
test: ## Run unit specs with race detector + coverage
	$(GOBIN)/ginkgo -r --label-filter='!integration' --race --cover --coverprofile=coverage.out

.PHONY: test-integration
test-integration: ## Run integration specs (Docker, or set TEST_DATABASE_URL to a disposable DB)
	$(GOBIN)/ginkgo -r --label-filter=integration

.PHONY: lint
lint: ## Run golangci-lint
	$(GOBIN)/golangci-lint run ./...

.PHONY: fmt
fmt: ## Format code
	gofmt -s -w .

.PHONY: db-up
db-up: ## Start only Postgres via docker compose
	docker compose -f ../docker-compose.yml up -d postgres

.PHONY: migrate-up
migrate-up: ## Apply all migrations
	$(GOBIN)/migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" up

.PHONY: migrate-down
migrate-down: ## Roll back the last migration
	$(GOBIN)/migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" down 1

.PHONY: seed
seed: ## Load demo data (idempotent) into DATABASE_URL
	psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -q -f db/seed/seed.sql

.PHONY: seed-docker
seed-docker: ## Load demo data into the docker compose database
	docker compose -f ../docker-compose.yml exec -T postgres psql -U ims -d ims -v ON_ERROR_STOP=1 -q < db/seed/seed.sql

.PHONY: db-reset
db-reset: ## DESTRUCTIVE: drop the public schema, re-run migrations and seed (DATABASE_URL)
	psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -q -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
	$(MAKE) migrate-up seed

.PHONY: migrate-new
migrate-new: ## Create a migration: make migrate-new name=create_users
	$(GOBIN)/migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

.PHONY: sqlc
sqlc: ## Generate type-safe query code
	$(GOBIN)/sqlc generate

.PHONY: sqlc-check
sqlc-check: ## Fail if generated query code is out of date
	$(GOBIN)/sqlc diff

SWAG_FLAGS := -g main.go -d ./cmd/api,./internal/handler,./internal/httpx --outputTypes go,json,yaml --requiredByDefault

.PHONY: swag
swag: ## Generate Swagger docs into docs/ (served at /swagger/index.html)
	$(GOBIN)/swag fmt -d ./cmd/api,./internal/handler
	$(GOBIN)/swag init $(SWAG_FLAGS) -o docs

.PHONY: swag-check
swag-check: ## Fail if docs/ is out of date with the handler annotations
	@$(GOBIN)/swag init $(SWAG_FLAGS) -o tmp/swag-check/docs >/dev/null 2>&1
	@if diff -r docs tmp/swag-check/docs >/dev/null; then echo "docs/ is up to date"; \
	  else echo "docs/ is out of date: run make swag"; exit 1; fi

.PHONY: docker-build
docker-build: ## Build the API Docker image
	docker build -t ims-api:local .
