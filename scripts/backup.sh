#!/bin/bash
# Backup script for Chamada Praças PostgreSQL database
# Runs via cron daily at 03:00

set -euo pipefail

# Configuration
BACKUP_DIR="${BACKUP_DIR:-/mnt/block-volume/backups}"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-7}"
DATE=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="${BACKUP_DIR}/chamada_pracas_${DATE}.sql.gz"
LATEST_LINK="${BACKUP_DIR}/latest.sql.gz"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
    echo -e "${GREEN}[$(date '+%Y-%m-%d %H:%M:%S')] [INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[$(date '+%Y-%m-%d %H:%M:%S')] [WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR]${NC} $1"
}

# Load environment
if [[ -f ".env.production" ]]; then
    source .env.production
else
    log_error ".env.production not found"
    exit 1
fi

# Create backup directory
mkdir -p "$BACKUP_DIR"

log_info "Starting database backup..."

# Check if postgres container is running
if ! docker compose -f docker-compose.prod.yml ps postgres | grep -q "Up"; then
    log_error "PostgreSQL container is not running"
    exit 1
fi

# Perform backup
log_info "Dumping database to $BACKUP_FILE"
if docker compose -f docker-compose.prod.yml exec -T postgres pg_dump \
    -U postgres \
    -d chamada_pracas \
    --no-owner \
    --no-privileges \
    --clean \
    --if-exists \
    | gzip > "$BACKUP_FILE"; then

    log_info "Backup completed: $BACKUP_FILE"

    # Update latest symlink
    ln -sf "$BACKUP_FILE" "$LATEST_LINK"
    log_info "Updated latest symlink"

    # Verify backup
    if [[ -s "$BACKUP_FILE" ]]; then
        SIZE=$(du -h "$BACKUP_FILE" | cut -f1)
        log_info "Backup size: $SIZE"
    else
        log_error "Backup file is empty!"
        exit 1
    fi

    # Offsite (opcional): copia o dump para o destino rclone configurado.
    # Configure BACKUP_REMOTE no .env.production (ex.: oci:bucket/pracas).
    if [[ -n "${BACKUP_REMOTE:-}" ]]; then
        if command -v rclone >/dev/null 2>&1; then
            log_info "Enviando backup para $BACKUP_REMOTE..."
            if rclone copy "$BACKUP_FILE" "$BACKUP_REMOTE" --no-traverse; then
                log_info "Backup offsite concluído"
            else
                log_error "Falha no backup offsite"
                exit 1
            fi
        else
            log_warn "BACKUP_REMOTE definido, mas rclone não está instalado; backup apenas local"
        fi
    fi

else
    log_error "pg_dump failed"
    rm -f "$BACKUP_FILE"
    exit 1
fi

# Cleanup old backups
log_info "Cleaning up backups older than $RETENTION_DAYS days..."
find "$BACKUP_DIR" -name "chamada_pracas_*.sql.gz" -type f -mtime +$RETENTION_DAYS -delete
REMAINING=$(find "$BACKUP_DIR" -name "chamada_pracas_*.sql.gz" -type f | wc -l)
log_info "Retained $REMAINING backup(s)"

log_info "Backup process completed successfully"