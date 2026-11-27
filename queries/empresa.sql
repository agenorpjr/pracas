-- name: CreateEmpresa :one
INSERT INTO empresas (nome, cnpj)
VALUES ($1, $2)
RETURNING id, nome, cnpj, codigo, ativo, criado_em, atualizado_em;

-- name: GetEmpresa :one
SELECT id, nome, cnpj, codigo, ativo, criado_em, atualizado_em
FROM empresas
WHERE id = $1;

-- name: GetEmpresaByCNPJ :one
SELECT id, nome, cnpj, codigo, ativo, criado_em, atualizado_em
FROM empresas
WHERE cnpj = $1;

-- name: GetEmpresaByCodigo :one
SELECT id, nome, cnpj, codigo, ativo, criado_em, atualizado_em
FROM empresas
WHERE lower(codigo) = lower($1);

-- name: ListEmpresas :many
SELECT id, nome, cnpj, codigo, ativo, criado_em, atualizado_em
FROM empresas
WHERE ativo = true
ORDER BY nome
LIMIT $1 OFFSET $2;

-- name: UpdateEmpresa :one
UPDATE empresas
SET nome = $2, cnpj = $3, ativo = $4, atualizado_em = NOW()
WHERE id = $1
RETURNING id, nome, cnpj, codigo, ativo, criado_em, atualizado_em;

-- name: DeleteEmpresa :exec
DELETE FROM empresas
WHERE id = $1;