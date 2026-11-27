#!/bin/bash
# Migration script for Chamada Praças
# Usage: ./scripts/migrate.sh [up|down|status|create <name>]

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

COMPOSE_FILE="docker-compose.prod.yml"
ENV_FILE=".env.production"

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Load environment
if [[ ! -f "$ENV_FILE" ]]; then
    log_error "Environment file $ENV_FILE not found"
    exit 1
fi

source "$ENV_FILE"

if [[ -z "${DATABASE_URL:-}" ]]; then
    log_error "DATABASE_URL not set in $ENV_FILE"
    exit 1
fi

# Check if postgres container is running
if ! docker compose -f "$COMPOSE_FILE" ps postgres | grep -q "Up"; then
    log_error "PostgreSQL container is not running"
    exit 1
fi

COMMAND="${1:-up}"

case "$COMMAND" in
    up)
        log_info "Running migrations UP..."
        docker compose -f "$COMPOSE_FILE" run --rm api goose -dir /migrations postgres "$DATABASE_URL" up
        log_info "Migrations completed"
        ;;

    down)
        log_warn "Running migration DOWN (rollback last)..."
        read -p "Type 'DOWN' to confirm rollback: " CONFIRM
        if [[ "$CONFIRM" == "DOWN" ]]; then
            docker compose -f "$COMPOSE_FILE" run --rm api goose -dir /migrations postgres "$DATABASE_URL" down
            log_info "Rollback completed"
        else
            log_info "Rollback cancelled"
        fi
        ;;

    status)
        log_info "Migration status:"
        docker compose -f "$COMPOSE_FILE" run --rm api goose -dir /migrations postgres "$DATABASE_URL" status
        ;;

    create)
        NAME="${2:-}"
        if [[ -z "$NAME" ]]; then
            log_error "Migration name required: ./scripts/migrate.sh create <name>"
            exit 1
        fi
        log_info "Creating migration: $NAME"
        docker compose -f "$COMPOSE_FILE" run --rm api goose -dir /migrations create "$NAME" sql
        log_info "Migration files created in migrations/"
        ;;

    *)
        log_error "Unknown command: $COMMAND"
        echo "Usage: $0 [up|down|status|create <name>]"
        exit 1
        ;;
esac