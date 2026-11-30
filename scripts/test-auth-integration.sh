#!/usr/bin/env bash
#
# Script para executar testes de integração PostgreSQL (Etapa 5.1)
# em ambiente descartável.
#
# NÃO executa containers existentes, NÃO altera .env, NÃO reinicia a API,
# NÃO aplica migrations no banco operacional.
#
# Uso: ./scripts/test-auth-integration.sh

set -euo pipefail

# ---------------------------------------------------------------------------
# 1. Execução a partir da raiz do repositório
# ---------------------------------------------------------------------------
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

# ---------------------------------------------------------------------------
# 2. Variáveis de configuração
# ---------------------------------------------------------------------------
POSTGRES_DB="chamada_pracas_test"
POSTGRES_USER="postgres"
POSTGRES_PASSWORD="postgres"
MIGRATIONS_DIR="migrations"
TEST_SUITE_PACKAGE="./internal/auth/..."
TEST_SUITE_RUN="TestIntegrationSuite"

# ---------------------------------------------------------------------------
# 3. Estado de limpeza (inicializado ANTES de qualquer recurso ser criado)
# ---------------------------------------------------------------------------
CONTAINER_ID=""

# ---------------------------------------------------------------------------
# 4. Função de limpeza (trap EXIT + INT + TERM)
# ---------------------------------------------------------------------------
cleanup() {
    local exit_code=$?

    # Desativa o trap EXIT para evitar recursão.
    trap - EXIT INT TERM 2>/dev/null || true

    # Se houve falha e o container existe, mostra seus logs antes de remover.
    if [ "$exit_code" -ne 0 ] && [ -n "$CONTAINER_ID" ]; then
        echo "==> Exibindo logs do container antes da limpeza (código de saída: $exit_code):" >&2
        docker logs "$CONTAINER_ID" 2>&1 || true
    fi

    # Remove somente o container criado pelo próprio script, com seus
    # volumes anônimos. Tolera container já removido.
    if [ -n "$CONTAINER_ID" ]; then
        echo "==> Removendo container criado pelo script (ID: $CONTAINER_ID)..."
        docker rm -f -v "$CONTAINER_ID" >/dev/null 2>&1 || true
        echo "==> Limpeza concluída"
    fi

    # Preserva o código de saída original, mesmo se logs ou limpeza falharem.
    exit "$exit_code"
}

cleanup_int() {
    echo "==> Interrupção recebida (INT), iniciando limpeza..." >&2
    cleanup
    exit 130
}

cleanup_term() {
    echo "==> Interrupção recebida (TERM), iniciando limpeza..." >&2
    cleanup
    exit 143
}

# Registra os traps ANTES de criar qualquer recurso.
trap cleanup EXIT
trap cleanup_int INT
trap cleanup_term TERM

# ---------------------------------------------------------------------------
# 3. Verificações de pré-requisitos
# ---------------------------------------------------------------------------
if ! command -v docker >/dev/null 2>&1; then
    echo "ERRO: docker não encontrado no PATH" >&2
    exit 1
fi

if ! command -v pg_isready >/dev/null 2>&1; then
    echo "ERRO: pg_isready não encontrado no PATH" >&2
    exit 1
fi

if ! command -v go >/dev/null 2>&1; then
    echo "ERRO: go não encontrado no PATH" >&2
    exit 1
fi

# ---------------------------------------------------------------------------
# 4. Iniciar container PostgreSQL descartável
#    - sem volumes persistentes
#    - container identificado automaticamente (sem nome fixo)
#    - porta escolhida automaticamente pelo Docker
#    - publicação somente em 127.0.0.1
# ---------------------------------------------------------------------------
echo "==> Iniciando container PostgreSQL descartável..."

CONTAINER_ID=$(docker run -d \
    --rm \
    -e POSTGRES_DB="$POSTGRES_DB" \
    -e POSTGRES_USER="$POSTGRES_USER" \
    -e POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
    -p 127.0.0.1::5432 \
    postgres:15-alpine)

if [ -z "$CONTAINER_ID" ]; then
    echo "ERRO: falha ao iniciar container PostgreSQL" >&2
    exit 1
fi

echo "==> Container iniciado: $CONTAINER_ID"

# ---------------------------------------------------------------------------
# 5. Capturar porta publicada automaticamente
# ---------------------------------------------------------------------------
HOST_PORT=$(docker port "$CONTAINER_ID" 5432/tcp | sed -E 's/.*:([0-9]+)$/\1/')

if [ -z "$HOST_PORT" ]; then
    echo "ERRO: não foi possível determinar a porta publicada do container" >&2
    exit 1
fi

# Segurança: nunca usar a porta do banco operacional (localhost:5434).
if [ "$HOST_PORT" = "5434" ]; then
    echo "ERRO: porta publicada ($HOST_PORT) coincide com a porta do banco operacional" >&2
    exit 1
fi

echo "==> Porta publicada: $HOST_PORT"

# ---------------------------------------------------------------------------
# 6. Construir TEST_DATABASE_URL e DATABASE_URL
# ---------------------------------------------------------------------------
TEST_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${HOST_PORT}/${POSTGRES_DB}?sslmode=disable"
DATABASE_URL="$TEST_DATABASE_URL"

export TEST_DATABASE_URL
export DATABASE_URL

echo "==> TEST_DATABASE_URL=$TEST_DATABASE_URL"
echo "==> DATABASE_URL=$DATABASE_URL (apontando ao banco descartável)"

# ---------------------------------------------------------------------------
# 7. Espera limitada por pg_isready via TCP antes dos testes
# ---------------------------------------------------------------------------
echo "==> Aguardando PostgreSQL ficar pronto (pg_isready via TCP)..."

READY=0
for i in $(seq 1 30); do
    if pg_isready -h 127.0.0.1 -p "$HOST_PORT" -U "$POSTGRES_USER" -d "$POSTGRES_DB" >/dev/null 2>&1; then
        READY=1
        break
    fi
    sleep 1
done

if [ "$READY" -ne 1 ]; then
    echo "ERRO: PostgreSQL não ficou pronto após 30s" >&2
    exit 1
fi

echo "==> PostgreSQL está pronto"

# ---------------------------------------------------------------------------
# 8. Verificação de segurança: rejeitar banco que não seja explicitamente de teste
#    - usa parser de URL (net/url equivalente via shell), não busca por substring
# ---------------------------------------------------------------------------
DB_NAME_FROM_URL=$(echo "$TEST_DATABASE_URL" | sed -E 's/.*\/([^?]+).*$/\1/')
if [ "$DB_NAME_FROM_URL" != "$POSTGRES_DB" ]; then
    echo "ERRO: banco de destino não é o banco de teste esperado ($POSTGRES_DB), encontrado: $DB_NAME_FROM_URL" >&2
    exit 1
fi

# ---------------------------------------------------------------------------
# 9. Aplicar migrations no banco descartável (responsável pelo bootstrap)
#    - goose aplica todas as migrations do diretório migrations/
#    - caminho resolvido a partir da raiz do repositório
#    - falha de migration interrompe a execução (set -e)
# ---------------------------------------------------------------------------
echo "==> Aplicando migrations no banco de teste..."
if ! command -v goose >/dev/null 2>&1; then
    echo "ERRO: goose não encontrado no PATH (necessário para aplicar migrations)" >&2
    exit 1
fi

if [ ! -d "$MIGRATIONS_DIR" ]; then
    echo "ERRO: diretório de migrations não encontrado: $MIGRATIONS_DIR" >&2
    exit 1
fi

goose -dir "$MIGRATIONS_DIR" postgres "$TEST_DATABASE_URL" up

echo "==> Migrations aplicadas com sucesso"

# ---------------------------------------------------------------------------
# 10. Executar os testes
#     - seleciona testes reais (TestIntegrationSuite)
#     - não trata "no tests to run" ou suíte pulada como sucesso
#     - preserva código de saída dos testes
# ---------------------------------------------------------------------------
echo "==> Executando testes de integração: $TEST_SUITE_RUN"

TEST_EXIT_CODE=0
go test -race -run "$TEST_SUITE_RUN" -v "$TEST_SUITE_PACKAGE" || TEST_EXIT_CODE=$?

if [ "$TEST_EXIT_CODE" -ne 0 ]; then
    echo "==> Testes falharam com código de saída: $TEST_EXIT_CODE" >&2
fi

# ---------------------------------------------------------------------------
# 11. Executar testes HTTP de integração (Etapa 5.2)
# ---------------------------------------------------------------------------
echo "==> Executando testes HTTP de integração: TestHTTPIntegrationSuite"

HTTP_TEST_EXIT_CODE=0
go test -race -run "TestHTTPIntegrationSuite" -v "./internal/handler/..." || HTTP_TEST_EXIT_CODE=$?

if [ "$HTTP_TEST_EXIT_CODE" -ne 0 ]; then
    echo "==> Testes HTTP falharam com código de saída: $HTTP_TEST_EXIT_CODE" >&2
fi

# ---------------------------------------------------------------------------
# 12. Executar testes de integração da listagem de tickets
# ---------------------------------------------------------------------------
echo "==> Executando testes de integração da listagem de tickets: TestTicketListIntegrationSuite"

LIST_TEST_EXIT_CODE=0
go test -race -run "TestTicketListIntegrationSuite" -v "./internal/handler/..." || LIST_TEST_EXIT_CODE=$?

if [ "$LIST_TEST_EXIT_CODE" -ne 0 ]; then
    echo "==> Testes da listagem de tickets falharam com código de saída: $LIST_TEST_EXIT_CODE" >&2
fi

# ---------------------------------------------------------------------------
# 13. Executar testes de integração do cancelamento de tickets
# ---------------------------------------------------------------------------
echo "==> Executando testes de integração do cancelamento: TestTicketCancelIntegrationSuite"

CANCEL_TEST_EXIT_CODE=0
go test -race -run "TestTicketCancelIntegrationSuite" -v "./internal/handler/..." || CANCEL_TEST_EXIT_CODE=$?

if [ "$CANCEL_TEST_EXIT_CODE" -ne 0 ]; then
    echo "==> Testes do cancelamento falharam com código de saída: $CANCEL_TEST_EXIT_CODE" >&2
fi

# ---------------------------------------------------------------------------
# 14. Executar testes de integração do hard delete de empresa
# ---------------------------------------------------------------------------
echo "==> Executando testes de integração do hard delete de empresa: TestEmpresaDeleteIntegrationSuite"

DELETE_TEST_EXIT_CODE=0
go test -race -run "TestEmpresaDeleteIntegrationSuite" -v "./internal/handler/..." || DELETE_TEST_EXIT_CODE=$?

if [ "$DELETE_TEST_EXIT_CODE" -ne 0 ]; then
    echo "==> Testes do hard delete falharam com código de saída: $DELETE_TEST_EXIT_CODE" >&2
fi

# Retorna erro se qualquer um dos testes falhou
if [ "$TEST_EXIT_CODE" -ne 0 ] || [ "$HTTP_TEST_EXIT_CODE" -ne 0 ] || [ "$LIST_TEST_EXIT_CODE" -ne 0 ] || [ "$CANCEL_TEST_EXIT_CODE" -ne 0 ] || [ "$DELETE_TEST_EXIT_CODE" -ne 0 ]; then
    exit 1
fi

exit 0
