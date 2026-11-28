.PHONY: up down run migrate-up migrate-down test build vet fmt

# Docker Compose commands
up:
	docker compose up -d

down:
	docker compose down

# Run the API server
run:
	go run ./cmd/api

# Database migrations
# Prioriza DATABASE_URL do ambiente; se ausente, lê de .env (quando existir).
# Assim `make migrate-up` funciona sem .env local (ex.: CI com a variável exportada).
DATABASE_URL ?= $(shell [ -f .env ] && grep -E '^DATABASE_URL=' .env | cut -d '=' -f2- || true)

migrate-up:
	@if [ -z "$(DATABASE_URL)" ]; then \
		echo "DATABASE_URL não definido: exporte a variável ou crie um .env"; \
		exit 1; \
	fi
	goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	@if [ -z "$(DATABASE_URL)" ]; then \
		echo "DATABASE_URL não definido: exporte a variável ou crie um .env"; \
		exit 1; \
	fi
	goose -dir migrations postgres "$(DATABASE_URL)" down

# Testing
test:
	go test -race ./...

# Build
build:
	go build -o bin/api ./cmd/api

# Code quality
vet:
	go vet ./...

fmt:
	gofmt -w .

# Install development tools
install-tools:
	go install github.com/pressly/goose/v3/cmd/goose@latest
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest

# Generate sqlc code
sqlc-generate:
	sqlc generate

# Help
help:
	@echo "Available commands:"
	@echo "  make up           - Start PostgreSQL container"
	@echo "  make down         - Stop PostgreSQL container"
	@echo "  make run          - Run the API server"
	@echo "  make migrate-up   - Run database migrations up"
	@echo "  make migrate-down - Run database migrations down"
	@echo "  make test         - Run tests with race detector"
	@echo "  make build        - Build the API binary"
	@echo "  make vet          - Run go vet"
	@echo "  make fmt          - Run gofmt"
	@echo "  make install-tools - Install goose and sqlc"
	@echo "  make sqlc-generate - Generate sqlc code"