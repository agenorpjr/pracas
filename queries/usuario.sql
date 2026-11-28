-- name: CreateUsuario :one
INSERT INTO usuarios (empresa_id, loja_id, nome, email, senha_hash)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em, is_platform_admin;

-- name: GetUsuario :one
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em, is_platform_admin
FROM usuarios
WHERE id = $1;

-- name: GetUsuarioByEmail :one
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em, is_platform_admin
FROM usuarios
WHERE email = $1 AND empresa_id = $2;

-- name: GetUsuarioByEmailOnly :one
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em, is_platform_admin
FROM usuarios
WHERE email = $1;

-- name: GetUsuariosByEmail :many
-- Login multi-tenant: retorna todos os usuários com o e-mail (case-insensitive)
-- junto do código da empresa, para desambiguar quando o e-mail se repete entre tenants.
SELECT u.id, u.empresa_id, u.loja_id, u.nome, u.email, u.senha_hash, u.ativo, u.criado_em, u.atualizado_em, u.is_platform_admin,
       e.codigo AS empresa_codigo
FROM usuarios u
JOIN empresas e ON e.id = u.empresa_id
WHERE lower(u.email) = lower($1)
ORDER BY u.criado_em, u.id;

-- name: ListUsuarios :many
SELECT id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em, is_platform_admin
FROM usuarios
WHERE empresa_id = $1
ORDER BY nome
LIMIT $2 OFFSET $3;

-- name: UpdateUsuario :one
UPDATE usuarios
SET loja_id = $3, nome = $4, email = $5, ativo = $6, atualizado_em = NOW()
WHERE id = $1 AND empresa_id = $2
RETURNING id, empresa_id, loja_id, nome, email, senha_hash, ativo, criado_em, atualizado_em, is_platform_admin;

-- name: UpdateUsuarioSenha :exec
UPDATE usuarios
SET senha_hash = $3, atualizado_em = NOW()
WHERE id = $1 AND empresa_id = $2;

-- name: DeleteUsuario :exec
DELETE FROM usuarios
WHERE id = $1 AND empresa_id = $2;

-- name: SetPlatformAdmin :exec
-- Liga/desliga o flag de super-admin de plataforma (cross-tenant).
UPDATE usuarios
SET is_platform_admin = $2, atualizado_em = NOW()
WHERE id = $1;
