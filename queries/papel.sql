-- name: CreatePapel :one
INSERT INTO papeis (empresa_id, nome)
VALUES ($1, $2)
RETURNING id, empresa_id, nome, criado_em;

-- name: GetPapel :one
SELECT id, empresa_id, nome, criado_em
FROM papeis
WHERE id = $1;

-- name: GetPapelByNome :one
SELECT id, empresa_id, nome, criado_em
FROM papeis
WHERE empresa_id = $1 AND nome = $2;

-- name: ListPapeis :many
SELECT id, empresa_id, nome, criado_em
FROM papeis
WHERE empresa_id = $1
ORDER BY nome
LIMIT $2 OFFSET $3;

-- name: UpdatePapel :one
UPDATE papeis
SET nome = $3
WHERE id = $1 AND empresa_id = $2
RETURNING id, empresa_id, nome, criado_em;

-- name: DeletePapel :exec
DELETE FROM papeis
WHERE id = $1 AND empresa_id = $2;