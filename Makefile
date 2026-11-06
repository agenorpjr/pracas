.PHONY: up down run migrate-up migrate-down test build vet fmt

# Docker Compose commands
up:
	docker-compose up -d

down:
	docker-compose down

# Run the API server
run:
	go run ./cmd/api

# Database migrations
migrate-up:
	goose -dir migrations postgres "$(shell grep DATABASE_URL .env | cut -d '=' -f2-)" up

migrate-down:
	goose -dir migrations postgres "$(shell grep DATABASE_URL .env | cut -d '=' -f2-)" down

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