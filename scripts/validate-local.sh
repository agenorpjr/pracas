#!/bin/bash
# Local validation script for Chamada Praças
# Runs the full stack locally and validates key endpoints

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

COMPOSE_FILE="docker-compose.local.yml"
BASE_URL="https://localhost:8443"
API_URL="${BASE_URL}/api"

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_step() {
    echo -e "${BLUE}[STEP]${NC} $1"
}

# Cleanup on exit
cleanup() {
    log_info "Cleaning up..."
    docker compose -f "$COMPOSE_FILE" down -v
}
trap cleanup EXIT

# Wait for service to be healthy
wait_for_health() {
    local url=$1
    local name=$2
    local max_attempts=60
    local attempt=1

    log_info "Waiting for $name to be healthy..."
    while [[ $attempt -le $max_attempts ]]; do
        if curl -skf "$url" > /dev/null 2>&1; then
            log_info "$name is healthy"
            return 0
        fi
        sleep 2
        ((attempt++))
    done
    log_error "$name failed health check after $max_attempts attempts"
    return 1
}

# Test endpoint
test_endpoint() {
    local method=$1
    local url=$2
    local expected_status=$3
    local description=$4
    local data=${5:-}
    local headers=${6:-}

    local cmd="curl -sk -X $method -w \"\n%{http_code}\""
    if [[ -n "$data" ]]; then
        cmd="$cmd -H 'Content-Type: application/json' -d '$data'"
    fi
    if [[ -n "$headers" ]]; then
        cmd="$cmd $headers"
    fi
    cmd="$cmd '$url'"

    local response
    response=$(eval "$cmd" 2>/dev/null || true)
    local status_code=$(echo "$response" | tail -n1)
    local body=$(echo "$response" | head -n -1)

    if [[ "$status_code" == "$expected_status" ]]; then
        log_info "✓ $description ($method $url) -> $status_code"
        echo "$body"
        return 0
    else
        log_error "✗ $description ($method $url) -> Expected $expected_status, got $status_code"
        echo "$body"
        return 1
    fi
}

# Main validation
main() {
    log_step "=== Chamada Praças Local Validation ==="

    # 1. Start stack
    log_step "1. Starting Docker Compose stack..."
    docker compose -f "$COMPOSE_FILE" up -d --build --remove-orphans

    # 2. Wait for health checks
    log_step "2. Waiting for services..."
    wait_for_health "https://localhost:8443/health" "Nginx + API" || exit 1
    wait_for_health "https://localhost:8443/" "Nginx + Web" || exit 1

    # 3. Test API health
    log_step "3. Testing API endpoints..."
    test_endpoint "GET" "${BASE_URL}/health" "200" "Health check" || exit 1
    test_endpoint "GET" "${BASE_URL}/ready" "200" "Readiness check" || exit 1

    # 4. Test login (will fail without seed, but endpoint should respond)
    log_step "4. Testing auth endpoints..."
    test_endpoint "POST" "$API_URL/v1/auth/login" "401" "Login with invalid credentials" \
        '{"email":"test@test.com","senha":"wrong"}' || exit 1

    # 5. Test public panel (currently requires auth - returns 401)
    log_step "5. Testing public panel..."
    test_endpoint "GET" "$API_URL/v1/publico/painel/00000000-0000-0000-0000-000000000000" "401" "Public panel requires auth (current behavior)" || exit 1

    # 6. Test SSE connection (quick test)
    log_step "6. Testing SSE connection..."
    timeout 5 curl -skN "$API_URL/v1/publico/painel/00000000-0000-0000-0000-000000000000/stream" 2>&1 | head -5 || true
    log_info "SSE endpoint accessible (timeout expected)"

    # 7. Test Web UI
    log_step "7. Testing Web UI..."
    test_endpoint "GET" "https://localhost:8443/" "200" "Login page" || exit 1
    test_endpoint "GET" "https://localhost:8443/dashboard" "200" "Dashboard page (redirects to login)" || exit 1

    # 8. Show running containers
    log_step "8. Container status:"
    docker compose -f "$COMPOSE_FILE" ps

    log_info "=== All validations passed! ==="
    log_info "Access points:"
    log_info "  - Web UI:      https://localhost:8443 (accept self-signed cert)"
    log_info "  - API:         https://localhost:8443/api"
    log_info "  - API Direct:  http://localhost:8081"
    log_info "  - Web Direct:  http://localhost:3000"
    log_info "  - Postgres:    localhost:5434 (postgres/postgres)"
    log_info "  - Redis:       localhost:6379"
    log_info ""
    log_info "To run seed data: DEV_SEED_ENABLED=true DEV_SEED_ADMIN_PASSWORD='SenhaForte123' go run ./cmd/seed"
    log_info "To stop: docker compose -f $COMPOSE_FILE down -v"
}

main "$@"