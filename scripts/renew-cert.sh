#!/bin/bash
# Renova o certificado Let's Encrypt e recarrega o nginx.
#
# Uso: ./scripts/renew-cert.sh
#
# Agende no cron do host (ex.: diariamente às 03:30):
#   30 3 * * * cd /caminho/do/projeto && ./scripts/renew-cert.sh >> /var/log/chamada-pracas-cert.log 2>&1
#
# O serviço `certbot` do compose também roda `certbot renew` a cada 12h, mas
# não consegue recarregar o nginx (container separado). Este script faz as duas
# coisas e é a forma recomendada de manter a renovação em dia.

set -euo pipefail

cd "$(dirname "$0")/.."

COMPOSE_FILE="docker-compose.prod.yml"
ENV_FILE=".env.production"

if [[ ! -f "$ENV_FILE" ]]; then
    echo "[renew-cert] arquivo $ENV_FILE não encontrado"
    exit 1
fi

compose() {
    docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" "$@"
}

echo "[renew-cert] renovando certificados..."
compose run --rm --entrypoint certbot certbot renew --quiet

echo "[renew-cert] recarregando nginx..."
compose exec -T nginx nginx -s reload

echo "[renew-cert] concluído."
