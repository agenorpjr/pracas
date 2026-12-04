#!/bin/bash
# Diagnóstico seguro de produção: certificado, variáveis e containers.
# Não imprime valores de segredos — apenas se estão definidos.
#
# Uso (no servidor, na raiz do projeto):
#   ./scripts/check-prod.sh
#
# Opcional: CERT_DOMAIN=outro.dominio ./scripts/check-prod.sh

set -uo pipefail

DOMAIN="${CERT_DOMAIN:-pracas.intelligate.com.br}"
ENV_FILE=".env.production"
COMPOSE_FILE="docker-compose.prod.yml"

echo "== Certificado de $DOMAIN =="
if command -v openssl >/dev/null 2>&1; then
    echo | openssl s_client -servername "$DOMAIN" -connect "$DOMAIN:443" 2>/dev/null \
        | openssl x509 -noout -subject -issuer -dates 2>/dev/null \
        || echo "Não foi possível ler o certificado (porta 443 fechada ou DNS errado?)"
else
    echo "openssl não encontrado; instale com: apt install openssl"
fi

echo
echo "== Variáveis no $ENV_FILE =="
if [[ -f "$ENV_FILE" ]]; then
    for v in \
        POSTGRES_PASSWORD JWT_SECRET METRICS_TOKEN \
        CERT_DOMAIN CERTBOT_EMAIL CORS_ALLOWED_ORIGINS \
        ALERTMANAGER_EMAIL_TO ALERTMANAGER_SMTP_SMARTHOST \
        ALERTMANAGER_SMTP_FROM ALERTMANAGER_SMTP_USERNAME \
        ALERTMANAGER_SMTP_PASSWORD BACKUP_REMOTE; do
        line=$(grep -E "^${v}=" "$ENV_FILE" | tail -1 || true)
        if [[ -z "$line" ]]; then
            echo "$v: AUSENTE"
        else
            val="${line#*=}"
            if [[ -z "$val" || "$val" == CHANGE_ME* ]]; then
                echo "$v: VAZIO/PLACEHOLDER"
            else
                echo "$v: definido"
            fi
        fi
    done
else
    echo "$ENV_FILE não encontrado"
fi

echo
echo "== Containers =="
if command -v docker >/dev/null 2>&1; then
    docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" ps 2>/dev/null \
        || echo "docker compose indisponível ou stack não está no ar"
else
    echo "docker não encontrado"
fi

echo
echo "== Health =="
curl -fsk "https://$DOMAIN/health" && echo || echo "health falhou"
curl -fsk "https://$DOMAIN/ready" && echo || echo "ready falhou"
