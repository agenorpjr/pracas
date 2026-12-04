#!/bin/bash
# Rotaciona a senha do usuário postgres e reinicia a API.
#
# Uso (no servidor, na raiz do projeto):
#   ./scripts/rotate-db-password.sh
#
# O script:
#   1. gera uma senha forte (48 caracteres hexadecimais);
#   2. atualiza POSTGRES_PASSWORD no .env.production;
#   3. altera a senha dentro do Postgres (conexão local via trust);
#   4. recria o container da API para pegar o novo DATABASE_URL.
#
# A senha não é impressa na tela.

set -euo pipefail

cd "$(dirname "$0")/.."

ENV_FILE=".env.production"
COMPOSE_FILE="docker-compose.prod.yml"

if [[ ! -f "$ENV_FILE" ]]; then
    echo "Arquivo $ENV_FILE não encontrado"
    exit 1
fi

NEW_PASS=$(openssl rand -hex 24)

if grep -q '^POSTGRES_PASSWORD=' "$ENV_FILE"; then
    sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$NEW_PASS|" "$ENV_FILE"
else
    printf '\nPOSTGRES_PASSWORD=%s\n' "$NEW_PASS" >> "$ENV_FILE"
fi

echo "[rotate-db] alterando a senha no Postgres..."
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" exec -T postgres \
    psql -U postgres -d chamada_pracas -c "ALTER USER postgres WITH PASSWORD '$NEW_PASS';"

echo "[rotate-db] recriando a API para usar a nova senha..."
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" up -d api

echo "[rotate-db] concluído. A senha não foi exibida."
