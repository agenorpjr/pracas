-- name: CreateLoja :one
INSERT INTO lojas (empresa_id, nome, codigo)
VALUES ($1, $2, $3)
RETURNING id, empresa_id, nome, codigo, ativo, criado_em, atualizado_em;

-- name: GetLoja :one
SELECT id, empresa_id, nome, codigo, ativo, criado_em, atualizado_em
FROM lojas
WHERE id = $1;

-- name: GetLojaByCodigoAndEmpresa :one
SELECT id, empresa_id, nome, codigo, ativo, criado_em, atualizado_em
FROM lojas
WHERE empresa_id = $1 AND codigo = $2;

-- name: GetLojaByCodigoAndEmpresaExclude :one
SELECT id, empresa_id, nome, codigo, ativo, criado_em, atualizado_em
FROM lojas
WHERE empresa_id = $1 AND codigo = $2 AND id != $3;

-- name: ListLojas :many
SELECT id, empresa_id, nome, codigo, ativo, criado_em, atualizado_em
FROM lojas
WHERE empresa_id = $1 AND ativo = true
ORDER BY nome
LIMIT $2 OFFSET $3;

-- name: UpdateLoja :one
UPDATE lojas
SET nome = $3, codigo = $4, ativo = $5, atualizado_em = NOW()
WHERE id = $1 AND empresa_id = $2
RETURNING id, empresa_id, nome, codigo, ativo, criado_em, atualizado_em;

-- name: CountActivePracasByLoja :one
SELECT COUNT(*) FROM pracas
WHERE loja_id = $1 AND ativa = true;

-- name: CountActiveTicketsByLoja :one
SELECT COUNT(*) FROM tickets
WHERE loja_id = $1 AND status = 'ABERTO';

-- name: DeleteLoja :exec
DELETE FROM lojas
WHERE id = $1 AND empresa_id = $2;