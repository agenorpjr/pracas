-- name: AddPermissaoToPapel :exec
INSERT INTO papel_permissoes (papel_id, permissao_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemovePermissaoFromPapel :exec
DELETE FROM papel_permissoes
WHERE papel_id = $1 AND permissao_id = $2;

-- name: ListPermissoesByPapel :many
SELECT p.id, p.chave, p.descricao, p.criado_em
FROM permissoes p
JOIN papel_permissoes pp ON p.id = pp.permissao_id
WHERE pp.papel_id = $1
ORDER BY p.chave;