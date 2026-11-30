#!/bin/sh
# Renderiza o template do Alertmanager substituindo ${VAR} pelo ambiente do
# container e inicia o Alertmanager (5.45).
#
# O Alertmanager não expande variáveis de ambiente nativamente, então a
# substituição é feita aqui. A lista de variáveis é explícita para não tocar em
# outros "$" que apareçam no arquivo.
set -eu

TEMPLATE="${ALERTMANAGER_TEMPLATE:-/etc/alertmanager/alertmanager.yml.tmpl}"
OUTPUT="${ALERTMANAGER_CONFIG:-/tmp/alertmanager.yml}"

VARS="ALERTMANAGER_WEBHOOK_URL ALERTMANAGER_WEBHOOK_CRITICAL_URL \
ALERTMANAGER_EMAIL_TO ALERTMANAGER_SMTP_SMARTHOST ALERTMANAGER_SMTP_FROM \
ALERTMANAGER_SMTP_USERNAME ALERTMANAGER_SMTP_PASSWORD"

cp "$TEMPLATE" "$OUTPUT"

for var in $VARS; do
    value=$(printenv "$var" 2>/dev/null || true)
    # Escapa os caracteres especiais do sed no valor de substituição.
    escaped=$(printf '%s' "$value" | sed -e 's/[&|\\]/\\&/g')
    sed -i "s|\${$var}|$escaped|g" "$OUTPUT"
done

exec /bin/alertmanager \
    --config.file="$OUTPUT" \
    --storage.path=/alertmanager \
    --web.external-url=http://localhost:9093
