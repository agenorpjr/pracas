#!/bin/bash
# Restore script for Chamada Praças PostgreSQL database
# Usage: ./scripts/restore.sh [backup_file]

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

BACKUP_DIR="/mnt/block-volume/backups"

log_info() {
    echo -e "${GREEN}[$(date '+%Y-%m-%d %H:%M:%S')] [INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[$(date '+%Y-%m-%d %H:%M:%S')] [WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR]${NC} $1"
}

# Determine backup file
if [[ $# -eq 1 ]]; then
    BACKUP_FILE="$1"
else
    BACKUP_FILE="${BACKUP_DIR}/latest.sql.gz"
fi

# Resolve symlink if needed
if [[ -L "$BACKUP_FILE" ]]; then
    BACKUP_FILE=$(readlink -f "$BACKUP_FILE")
fi

if [[ ! -f "$BACKUP_FILE" ]]; then
    log_error "Backup file not found: $BACKUP_FILE"
    log_info "Available backups:"
    ls -lh "$BACKUP_DIR"/chamada_pracas_*.sql.gz 2>/dev/null || log_warn "No backups found"
    exit 1
fi

log_warn "=========================================="
log_warn "DATABASE RESTORE - DESTRUCTIVE OPERATION"
log_warn "=========================================="
log_warn "This will REPLACE the current database!"
log_warn "Backup file: $BACKUP_FILE"
log_warn "=========================================="

read -p "Type 'RESTORE' to confirm: " CONFIRM
if [[ "$CONFIRM" != "RESTORE" ]]; then
    log_info "Restore cancelled"
    exit 0
fi

# Load environment
if [[ -f ".env.production" ]]; then
    source .env.production
else
    log_error ".env.production not found"
    exit 1
fi

# Check if postgres container is running
if ! docker compose -f docker-compose.prod.yml ps postgres | grep -q "Up"; then
    log_error "PostgreSQL container is not running"
    exit 1
fi

log_info "Stopping API to prevent connections..."
docker compose -f docker-compose.prod.yml stop api

log_info "Restoring database from $BACKUP_FILE..."
if gunzip -c "$BACKUP_FILE" | docker compose -f docker-compose.prod.yml exec -T postgres psql \
    -U postgres \
    -d chamada_pracas \
    --quiet \
    --no-psqlrc; then

    log_info "Database restored successfully"

else
    log_error "Restore failed!"
    docker compose -f docker-compose.prod.yml start api
    exit 1
fi

log_info "Starting API..."
docker compose -f docker-compose.prod.yml start api

log_info "Waiting for API to be healthy..."
sleep 5
for i in {1..30}; do
    if curl -sf http://localhost/health > /dev/null 2>&1; then
        log_info "API is healthy"
        break
    fi
    sleep 2
done

log_info "Restore completed successfully"