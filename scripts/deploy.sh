#!/bin/bash
# Deploy script for Chamada Praças production
# Usage: ./scripts/deploy.sh [--pull] [--migrate]

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

COMPOSE_FILE="docker-compose.prod.yml"
ENV_FILE=".env.production"
PULL_IMAGES=false
RUN_MIGRATIONS=false

# Parse arguments
for arg in "$@"; do
    case $arg in
        --pull)
            PULL_IMAGES=true
            shift
            ;;
        --migrate)
            RUN_MIGRATIONS=true
            shift
            ;;
        *)
            echo "Unknown argument: $arg"
            echo "Usage: $0 [--pull] [--migrate]"
            exit 1
            ;;
    esac
done

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check prerequisites
check_prereqs() {
    log_info "Checking prerequisites..."

    if [[ ! -f "$COMPOSE_FILE" ]]; then
        log_error "Compose file $COMPOSE_FILE not found"
        exit 1
    fi

    if [[ ! -f "$ENV_FILE" ]]; then
        log_error "Environment file $ENV_FILE not found"
        log_info "Copy .env.example to $ENV_FILE and fill in production values"
        exit 1
    fi

    # Check required env vars
    source "$ENV_FILE"
    required_vars=("POSTGRES_PASSWORD" "JWT_SECRET")
    for var in "${required_vars[@]}"; do
        if [[ -z "${!var:-}" ]]; then
            log_error "Required environment variable $var is not set in $ENV_FILE"
            exit 1
        fi
    done

    # Check Docker and Compose
    if ! command -v docker &> /dev/null; then
        log_error "Docker not found"
        exit 1
    fi

    if ! docker compose version &> /dev/null; then
        log_error "Docker Compose not found"
        exit 1
    fi

    log_info "Prerequisites OK"
}

# Pull latest images
pull_images() {
    if [[ "$PULL_IMAGES" == true ]]; then
        log_info "Pulling latest images..."
        docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" pull
    fi
}

# Run database migrations
run_migrations() {
    if [[ "$RUN_MIGRATIONS" == true ]]; then
        log_info "Running database migrations..."
        docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" --profile migrate run --rm migrate up
    fi
}

# Deploy services
deploy() {
    log_info "Starting deployment..."

    # Build and start services
    docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" up -d --build --remove-orphans

    log_info "Waiting for services to be healthy..."
    sleep 10

    # Health checks
    check_health
}

# Check service health
check_health() {
    local max_attempts=30
    local attempt=1

    log_info "Checking API health..."
    while [[ $attempt -le $max_attempts ]]; do
        # O nginx redireciona HTTP -> HTTPS; validar direto no HTTPS evita
        # falso positivo (301 é sucesso para o curl sem -L). /ready valida
        # banco e bus SSE, não só o processo.
        if curl -fsk https://localhost/ready > /dev/null 2>&1; then
            log_info "API health check passed"
            break
        fi
        if [[ $attempt -eq $max_attempts ]]; then
            log_error "API health check failed after $max_attempts attempts"
            docker compose -f "$COMPOSE_FILE" logs api --tail=50
            exit 1
        fi
        sleep 2
        ((attempt++))
    done

    log_info "Checking Web health..."
    attempt=1
    while [[ $attempt -le $max_attempts ]]; do
        if curl -fsk https://localhost/ > /dev/null 2>&1; then
            log_info "Web health check passed"
            break
        fi
        if [[ $attempt -eq $max_attempts ]]; then
            log_error "Web health check failed after $max_attempts attempts"
            docker compose -f "$COMPOSE_FILE" logs web --tail=50
            exit 1
        fi
        sleep 2
        ((attempt++))
    done

    log_info "All health checks passed!"
}

# Show status
show_status() {
    log_info "Deployment complete. Service status:"
    docker compose -f "$COMPOSE_FILE" ps
}

# Main
main() {
    log_info "=== Chamada Praças Production Deploy ==="
    check_prereqs
    pull_images
    run_migrations
    deploy
    show_status
    log_info "=== Deploy successful ==="
}

main "$@"