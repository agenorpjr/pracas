-- name: CreateTicket :one
INSERT INTO tickets (loja_id, numero_senha, data_referencia, status, sequencia)
VALUES ($1, $2, $3, 'ABERTO', $4)
RETURNING id, loja_id, numero_senha, data_referencia, status, sequencia, criado_em, atualizado_em, finalizado_em;

-- name: GetTicket :one
SELECT id, loja_id, numero_senha, data_referencia, status, sequencia, criado_em, atualizado_em, finalizado_em
FROM tickets
WHERE id = $1;

-- name: GetTicketForUpdate :one
-- Adquire o lock da linha do ticket. Deve ser a primeira operação de qualquer
-- transição de estado, antes de qualquer alteração em ticket_pracas.
SELECT id, loja_id, numero_senha, data_referencia, status, sequencia, criado_em, atualizado_em, finalizado_em
FROM tickets
WHERE id = $1
FOR UPDATE;

-- name: GetTicketWithPracas :one
SELECT
    t.id, t.loja_id, t.numero_senha, t.data_referencia, t.status, t.sequencia, t.criado_em, t.atualizado_em, t.finalizado_em,
    tp.id as tp_id, tp.ticket_id, tp.praca_id, tp.status as tp_status, tp.pronto_em, tp.chamado_em, tp.rechamado_em, tp.retirado_em, tp.criado_em as tp_criado_em, tp.atualizado_em as tp_atualizado_em,
    p.id as p_id, p.loja_id as p_loja_id, p.nome as p_nome, p.descricao as p_descricao, p.cor as p_cor, p.ordem_exibicao as p_ordem_exibicao, p.ativa as p_ativa, p.criado_em as p_criado_em, p.atualizado_em as p_atualizado_em
FROM tickets t
LEFT JOIN ticket_pracas tp ON tp.ticket_id = t.id
LEFT JOIN pracas p ON p.id = tp.praca_id
WHERE t.id = $1
ORDER BY p.ordem_exibicao, p.nome;

-- name: ListTicketsByLoja :many
SELECT id, loja_id, numero_senha, data_referencia, status, sequencia, criado_em, atualizado_em, finalizado_em
FROM tickets
WHERE loja_id = $1
ORDER BY criado_em DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: GetOpenTicketForPracaByNumero :one
SELECT
    t.id, t.loja_id, t.numero_senha, t.status AS ticket_status,
    tp.id AS ticket_praca_id, tp.praca_id, tp.status AS praca_status,
    tp.pronto_em, tp.chamado_em, tp.rechamado_em, tp.retirado_em,
    p.nome AS praca_nome
FROM tickets t
JOIN ticket_pracas tp ON tp.ticket_id = t.id
JOIN pracas p ON p.id = tp.praca_id
WHERE t.loja_id = sqlc.arg(loja_id)
  AND t.data_referencia = sqlc.arg(data_referencia)
  AND t.numero_senha = sqlc.arg(numero_senha)
  AND t.status = 'ABERTO'
  AND tp.praca_id = sqlc.arg(praca_id);

-- name: CountTicketsByLoja :one
-- Coberto por idx_tickets_loja_criado_em (loja_id, criado_em, id): o COUNT(*)
-- por loja vira index-only scan em vez de full scan da tabela.
SELECT COUNT(*)
FROM tickets
WHERE loja_id = $1;

-- name: ListTicketPracasByTicketIDs :many
SELECT
    tp.id, tp.ticket_id, tp.praca_id, tp.status, tp.pronto_em, tp.chamado_em, tp.rechamado_em, tp.retirado_em, tp.criado_em, tp.atualizado_em,
    p.nome as praca_nome
FROM ticket_pracas tp
JOIN pracas p ON p.id = tp.praca_id
WHERE tp.ticket_id = ANY(sqlc.arg(ticket_ids)::uuid[])
ORDER BY p.ordem_exibicao, p.nome;

-- name: CancelTicket :one
-- Transição terminal guardada: só cancela ticket ABERTO.
UPDATE tickets
SET status = 'CANCELADO', atualizado_em = NOW()
WHERE id = $1 AND status = 'ABERTO'
RETURNING id, loja_id, numero_senha, data_referencia, status, criado_em, atualizado_em, finalizado_em;

-- name: FinalizeTicket :one
-- Transição terminal guardada: só finaliza ticket ABERTO.
UPDATE tickets
SET status = 'FINALIZADO', atualizado_em = NOW(), finalizado_em = NOW()
WHERE id = $1 AND status = 'ABERTO'
RETURNING id, loja_id, numero_senha, data_referencia, status, criado_em, atualizado_em, finalizado_em;

-- name: CreateTicketPraca :one
INSERT INTO ticket_pracas (ticket_id, praca_id, status)
VALUES ($1, $2, 'PENDENTE')
RETURNING id, ticket_id, praca_id, status, pronto_em, chamado_em, rechamado_em, retirado_em, criado_em, atualizado_em;

-- name: GetTicketPraca :one
SELECT id, ticket_id, praca_id, status, pronto_em, chamado_em, rechamado_em, retirado_em, criado_em, atualizado_em
FROM ticket_pracas
WHERE ticket_id = $1 AND praca_id = $2;

-- name: ListTicketPracasByTicket :many
SELECT id, ticket_id, praca_id, status, pronto_em, chamado_em, rechamado_em, retirado_em, criado_em, atualizado_em
FROM ticket_pracas
WHERE ticket_id = $1
ORDER BY criado_em;

-- name: UpdateTicketPracaPronto :one
UPDATE ticket_pracas
SET status = 'CHAMADO', pronto_em = NOW(), chamado_em = NOW(), atualizado_em = NOW()
WHERE ticket_id = $1 AND praca_id = $2 AND status = 'PENDENTE'
RETURNING id, ticket_id, praca_id, status, pronto_em, chamado_em, rechamado_em, retirado_em, criado_em, atualizado_em;

-- name: UpdateTicketPracaRechamar :one
UPDATE ticket_pracas
SET status = 'CHAMADO', rechamado_em = NOW(), atualizado_em = NOW()
WHERE ticket_id = $1 AND praca_id = $2 AND status = 'CHAMADO'
RETURNING id, ticket_id, praca_id, status, pronto_em, chamado_em, rechamado_em, retirado_em, criado_em, atualizado_em;

-- name: UpdateTicketPracaRetirar :one
UPDATE ticket_pracas
SET status = 'RETIRADO', retirado_em = NOW(), atualizado_em = NOW()
WHERE ticket_id = $1 AND praca_id = $2 AND status = 'CHAMADO'
RETURNING id, ticket_id, praca_id, status, pronto_em, chamado_em, rechamado_em, retirado_em, criado_em, atualizado_em;

-- name: CheckAllPracasRetiradas :one
-- Usa NOT EXISTS para evitar finalizar ticket sem ticket_pracas (COUNT(*) = 0 seria true).
-- Só finaliza se NÃO existir nenhuma praça PENDENTE ou CHAMADA.
SELECT NOT EXISTS (
    SELECT 1 FROM ticket_pracas
    WHERE ticket_id = $1 AND status IN ('PENDENTE', 'CHAMADO')
);

-- name: AcquireSenhaGenerationLock :exec
-- Serializa a geração de senha por loja+dia dentro da transação. Sem isso,
-- duas requisições concorrentes leem o mesmo MAX e colidem na unicidade.
SELECT pg_advisory_xact_lock(hashtext($1)::bigint);

-- name: GetNextSenhaNumber :one
-- Uses the new sequencia column for O(1) sequence generation
SELECT COALESCE(MAX(sequencia), 0) as max_seq
FROM tickets
WHERE loja_id = $1 AND data_referencia = $2;
-- name: GetNextSenhaNumberTyped :one
-- Returns typed int32 for sequence generation
SELECT COALESCE(MAX(sequencia), 0)::int as max_seq
FROM tickets
WHERE loja_id = $1 AND data_referencia = $2;

-- name: GetPracasByIds :many
SELECT id, loja_id, nome, descricao, cor, ordem_exibicao, ativa, criado_em, atualizado_em
FROM pracas
WHERE loja_id = $2
  AND id = ANY($1::uuid[])
  AND ativa = true;

-- name: GetChamadosByPraca :many
-- Somente tickets ABERTO aparecem no painel público. Tickets CANCELADO ou
-- FINALIZADO nunca são exibidos, mesmo que alguma praça ainda esteja CHAMADO.
SELECT
    tp.id, tp.ticket_id, tp.praca_id, tp.status, tp.pronto_em, tp.chamado_em, tp.rechamado_em, tp.retirado_em, tp.criado_em, tp.atualizado_em,
    t.numero_senha
FROM ticket_pracas tp
JOIN tickets t ON t.id = tp.ticket_id
WHERE tp.praca_id = $1
  AND tp.status = 'CHAMADO'
  AND t.status = 'ABERTO'
ORDER BY tp.chamado_em ASC;

-- name: GetTicketHistoryByPraca :many
-- Histórico de tickets chamados em uma praça, com filtro de data
SELECT
    tp.id, tp.ticket_id, tp.praca_id, tp.status, tp.pronto_em, tp.chamado_em, tp.rechamado_em, tp.retirado_em, tp.criado_em, tp.atualizado_em,
    t.numero_senha, t.data_referencia, t.status as ticket_status
FROM ticket_pracas tp
JOIN tickets t ON t.id = tp.ticket_id
WHERE tp.praca_id = $1
  AND tp.status IN ('CHAMADO', 'RETIRADO')
  AND t.data_referencia >= $2
  AND t.data_referencia <= $3
ORDER BY tp.chamado_em DESC;
