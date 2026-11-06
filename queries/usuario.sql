-- name: CreateUsuario :one
INSERT INTO usuarios (empresa_id, loja_id, nome, email, senha_hash)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em;

-- name: GetUsuario :one
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em
FROM usuarios
WHERE id = $1;

-- name: GetUsuarioByEmail :one
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em
FROM usuarios
WHERE email = $1 AND empresa_id = $2;

-- name: GetUsuarioByEmailOnly :one
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em
FROM usuarios
WHERE email = $1;

-- name: ListUsuarios :many
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em
FROM usuarios
WHERE empresa_id = $1 AND ativo = true
ORDER BY nome
LIMIT $2 OFFSET $3;

-- name: UpdateUsuario :one
UPDATE usuarios
SET loja_id = $3, nome = $4, email = $5, ativo = $6, atualizado_em = NOW()
WHERE id = $1 AND empresa_id = $2
RETURNING id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em;

-- name: UpdateUsuarioSenha :exec
UPDATE usuarios
SET senha_hash = $3, atualizado_em = NOW()
WHERE id = $1 AND empresa_id = $2;

-- name: DeleteUsuario :exec
DELETE FROM usuarios
WHERE id = $1 AND empresa_id = $2;