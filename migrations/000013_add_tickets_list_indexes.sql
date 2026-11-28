-- +goose Up
-- Índices para ListTickets (5.23).
--
-- 1) Paginação: ListTicketsByLoja ordena por (criado_em DESC, id DESC). O índice
--    composto permite ler a página direto do índice, sem sort em memória.
CREATE INDEX IF NOT EXISTS idx_tickets_loja_criado_em
    ON tickets (loja_id, criado_em DESC, id DESC);

-- 2) Índice parcial para tickets ABERTOS: acelera CountActiveTicketsByLoja e o
--    lookup de ticket aberto por praça sem indexar o histórico finalizado, que
--    é a maior parte da tabela. Também serve de cobertura para COUNT(*) por
--    loja quando o filtro é de tickets abertos.
CREATE INDEX IF NOT EXISTS idx_tickets_loja_aberto
    ON tickets (loja_id, data_referencia)
    WHERE status = 'ABERTO';

-- +goose Down
DROP INDEX IF EXISTS idx_tickets_loja_aberto;
DROP INDEX IF EXISTS idx_tickets_loja_criado_em;
