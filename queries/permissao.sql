-- name: CreatePermissao :one
INSERT INTO permissoes (chave, descricao)
VALUES ($1, $2)
RETURNING id, chave, descricao, criado_em;

-- name: GetPermissao :one
SELECT id, chave, descricao, criado_em
FROM permissoes
WHERE id = $1;

-- name: GetPermissaoByChave :one
SELECT id, chave, descricao, criado_em
FROM permissoes
WHERE chave = $1;

-- name: ListPermissoes :many
SELECT id, chave, descricao, criado_em
FROM permissoes
ORDER BY chave
LIMIT $1 OFFSET $2;

-- name: GetPermissoesByPapel :many
SELECT p.id, p.chave, p.descricao, p.criado_em
FROM permissoes p
JOIN papel_permissoes pp ON p.id = pp.permissao_id
WHERE pp.papel_id = $1
ORDER BY p.chave;

-- name: GetPermissoesByUsuario :many
SELECT DISTINCT p.id, p.chave, p.descricao, p.criado_em
FROM permissoes p
JOIN papel_permissoes pp ON p.id = pp.permissao_id
JOIN usuario_papeis up ON pp.papel_id = up.papel_id
WHERE up.usuario_id = $1
ORDER BY p.chave;