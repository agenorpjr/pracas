-- name: AddPapelGlobalToUsuario :exec
-- Insert a global role (loja_id = NULL). Conflict target is the partial
-- unique index idx_usuario_papeis_global on (usuario_id, papel_id)
-- WHERE loja_id IS NULL.
INSERT INTO usuario_papeis (usuario_id, papel_id, loja_id)
VALUES ($1, $2, NULL)
ON CONFLICT (usuario_id, papel_id) WHERE loja_id IS NULL
DO NOTHING;

-- name: AddPapelScopedToUsuario :exec
-- Insert a scoped role (loja_id IS NOT NULL). Conflict target is the
-- composite PK (id) — but we use the partial unique index columns for
-- clarity. The WHERE clause restricts conflict resolution to scoped rows.
INSERT INTO usuario_papeis (usuario_id, papel_id, loja_id)
VALUES ($1, $2, $3)
ON CONFLICT (usuario_id, papel_id, loja_id) WHERE loja_id IS NOT NULL
DO NOTHING;

-- name: RemovePapelFromUsuario :exec
DELETE FROM usuario_papeis
WHERE usuario_id = $1 AND papel_id = $2 AND (loja_id = $3 OR ($3 IS NULL AND loja_id IS NULL));

-- name: ListPapeisByUsuario :many
SELECT p.id, p.empresa_id, p.nome, p.criado_em, up.loja_id
FROM papeis p
JOIN usuario_papeis up ON p.id = up.papel_id
WHERE up.usuario_id = $1
ORDER BY p.nome;

-- name: GetUsuarioPapeisWithPermissoes :many
SELECT DISTINCT p.id as papel_id, p.nome as papel_nome, up.loja_id,
       perm.id as permissao_id, perm.chave as permissao_chave, perm.descricao as permissao_descricao
FROM usuario_papeis up
JOIN papeis p ON up.papel_id = p.id
JOIN papel_permissoes pp ON p.id = pp.papel_id
JOIN permissoes perm ON pp.permissao_id = perm.id
WHERE up.usuario_id = $1
ORDER BY p.nome, perm.chave;

-- name: RemovePapelByNomeFromUsuario :exec
-- Remove all role assignments for a user matching a specific role name
DELETE FROM usuario_papeis
WHERE usuario_id = $1 AND papel_id IN (
    SELECT p.id FROM papeis p WHERE p.empresa_id = $2 AND p.nome = $3
);
