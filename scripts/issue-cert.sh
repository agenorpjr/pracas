#!/bin/bash
# Emite o certificado Let's Encrypt para o domínio configurado em
# .env.production (CERT_DOMAIN / CERTBOT_EMAIL).
#
# Uso: ./scripts/issue-cert.sh [--force]
#
# Pré-requisitos:
#   - DNS de CERT_DOMAIN apontando para o servidor;
#   - portas 80 e 443 liberadas;
#   - nginx de produção no ar (o script sobe se necessário).
#
# O entrypoint do nginx gera um self-signed no caminho do domínio para o nginx
# subir antes do certbot. Este script remove essa linhagem self-signed (somente
# se issuer == subject) e emite o certificado real.

set -euo pipefail

COMPOSE_FILE="docker-compose.prod.yml"
ENV_FILE=".env.production"

if [[ ! -f "$ENV_FILE" ]]; then
    echo "[issue-cert] arquivo $ENV_FILE não encontrado"
    exit 1
fi

# shellcheck disable=SC1090
source "$ENV_FILE"

CERT_DOMAIN="${CERT_DOMAIN:?Defina CERT_DOMAIN no .env.production}"
CERTBOT_EMAIL="${CERTBOT_EMAIL:?Defina CERTBOT_EMAIL no .env.production}"

FORCE=false
if [[ "${1:-}" == "--force" ]]; then
    FORCE=true
fi

compose() {
    docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" "$@"
}

echo "[issue-cert] subindo nginx..."
compose up -d nginx

# Verifica se o certificado atual é self-signed (issuer == subject).
if compose exec -T nginx sh -c \
    "test -f /etc/letsencrypt/live/$CERT_DOMAIN/fullchain.pem && openssl x509 -in /etc/letsencrypt/live/$CERT_DOMAIN/fullchain.pem -noout -issuer -subject" 2>/dev/null \
    | awk 'NR==1{issuer=$0} NR==2{subject=$0} END{exit !(issuer==subject)}'; then
    echo "[issue-cert] removendo linhagem self-signed existente..."
    compose run --rm --entrypoint sh certbot -c \
        "rm -rf /etc/letsencrypt/live/$CERT_DOMAIN /etc/letsencrypt/archive/$CERT_DOMAIN /etc/letsencrypt/renewal/$CERT_DOMAIN.conf"
fi

echo "[issue-cert] emitindo certificado para $CERT_DOMAIN..."
if [[ "$FORCE" == true ]]; then
    compose run --rm --entrypoint certbot certbot \
        certonly --webroot -w /var/www/certbot \
        -d "$CERT_DOMAIN" \
        --email "$CERTBOT_EMAIL" \
        --agree-tos --no-eff-email --non-interactive --force-renewal
else
    compose run --rm --entrypoint certbot certbot \
        certonly --webroot -w /var/www/certbot \
        -d "$CERT_DOMAIN" \
        --email "$CERTBOT_EMAIL" \
        --agree-tos --no-eff-email --non-interactive
fi

echo "[issue-cert] recarregando nginx..."
compose exec -T nginx nginx -s reload

echo "[issue-cert] concluído. Verifique: curl -v https://$CERT_DOMAIN/health"
