-- name: CreatePraca :one
INSERT INTO pracas (loja_id, nome, descricao, cor, ordem_exibicao, ativa)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, loja_id, nome, descricao, cor, ordem_exibicao, ativa, criado_em, atualizado_em;

-- name: GetPraca :one
SELECT id, loja_id, nome, descricao, cor, ordem_exibicao, ativa, criado_em, atualizado_em
FROM pracas
WHERE id = $1;

-- name: GetPracaByLojaAndNome :one
SELECT id, loja_id, nome, descricao, cor, ordem_exibicao, ativa, criado_em, atualizado_em
FROM pracas
WHERE loja_id = $1 AND nome = $2;

-- name: ListPracasByLoja :many
SELECT id, loja_id, nome, descricao, cor, ordem_exibicao, ativa, criado_em, atualizado_em
FROM pracas
WHERE loja_id = $1
ORDER BY ordem_exibicao, nome
LIMIT $2 OFFSET $3;

-- name: ListPracasAtivasByLoja :many
SELECT id, loja_id, nome, descricao, cor, ordem_exibicao, ativa, criado_em, atualizado_em
FROM pracas
WHERE loja_id = $1 AND ativa = true
ORDER BY ordem_exibicao, nome;

-- name: UpdatePraca :one
UPDATE pracas
SET nome = $3, descricao = $4, cor = $5, ordem_exibicao = $6, ativa = $7, atualizado_em = NOW()
WHERE id = $1 AND loja_id = $2
RETURNING id, loja_id, nome, descricao, cor, ordem_exibicao, ativa, criado_em, atualizado_em;

-- name: CountActiveTicketPracasByPraca :one
SELECT COUNT(*) FROM ticket_pracas
WHERE praca_id = $1 AND status IN ('PENDENTE', 'PRONTO', 'CHAMADO');

-- name: DeletePraca :exec
DELETE FROM pracas
WHERE id = $1 AND loja_id = $2;
