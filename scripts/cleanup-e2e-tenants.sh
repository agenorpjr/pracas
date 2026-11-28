#!/bin/bash
# Remove definitivamente (hard delete) os tenants criados pelos testes E2E.
#
# A suíte E2E provisiona empresa + admin + loja + praça via API e, ao final,
# desativa tudo (soft delete) — a API não expõe hard delete de empresa. Este
# script limpa o resíduo acumulado no banco de DEV, apagando as empresas cujo
# nome começa com "E2E " ou "Empresa E2E ".
#
# Uso (somente ambiente de dev):
#   ./scripts/cleanup-e2e-tenants.sh --yes
#
# NUNCA rode em produção: o filtro é por prefixo de nome, mas o efeito é
# destrutivo (remove lojas, praças, tickets e usuários dessas empresas).

set -euo pipefail

COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.dev.yml}"
CONFIRM="${1:-}"

if [[ "$CONFIRM" != "--yes" ]]; then
    echo "Uso: $0 --yes"
    echo "Remove (hard delete) as empresas de teste cujo nome começa com 'E2E ' ou 'Empresa E2E '."
    echo "Somente para o banco de dev (${COMPOSE_FILE})."
    exit 1
fi

docker compose -f "$COMPOSE_FILE" exec -T postgres psql -U postgres -d chamada_pracas -v ON_ERROR_STOP=1 <<'SQL'
BEGIN;

CREATE TEMP TABLE e2e_empresas ON COMMIT DROP AS
    SELECT id, nome FROM empresas
    WHERE nome LIKE 'E2E %' OR nome LIKE 'Empresa E2E %';

CREATE TEMP TABLE e2e_lojas ON COMMIT DROP AS
    SELECT id FROM lojas WHERE empresa_id IN (SELECT id FROM e2e_empresas);

CREATE TEMP TABLE e2e_pracas ON COMMIT DROP AS
    SELECT id FROM pracas WHERE loja_id IN (SELECT id FROM e2e_lojas);

CREATE TEMP TABLE e2e_usuarios ON COMMIT DROP AS
    SELECT id FROM usuarios WHERE empresa_id IN (SELECT id FROM e2e_empresas);

-- Ordem respeita as FKs RESTRICT (tickets -> lojas, pracas -> lojas,
-- usuarios -> empresas, papeis -> empresas).
DELETE FROM ticket_pracas WHERE ticket_id IN (SELECT id FROM tickets WHERE loja_id IN (SELECT id FROM e2e_lojas));
DELETE FROM tickets WHERE loja_id IN (SELECT id FROM e2e_lojas);
DELETE FROM usuario_pracas WHERE praca_id IN (SELECT id FROM e2e_pracas) OR usuario_id IN (SELECT id FROM e2e_usuarios);
DELETE FROM usuario_papeis WHERE usuario_id IN (SELECT id FROM e2e_usuarios);
DELETE FROM sessoes WHERE usuario_id IN (SELECT id FROM e2e_usuarios);
DELETE FROM usuarios WHERE id IN (SELECT id FROM e2e_usuarios);
DELETE FROM pracas WHERE id IN (SELECT id FROM e2e_pracas);
DELETE FROM lojas WHERE id IN (SELECT id FROM e2e_lojas);
DELETE FROM papel_permissoes WHERE papel_id IN (SELECT id FROM papeis WHERE empresa_id IN (SELECT id FROM e2e_empresas));
DELETE FROM papeis WHERE empresa_id IN (SELECT id FROM e2e_empresas);
DELETE FROM empresas WHERE id IN (SELECT id FROM e2e_empresas);

COMMIT;
SQL

echo "Tenants E2E removidos do banco de dev."
