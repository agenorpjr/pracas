-- +goose Up
-- Create tickets and ticket_pracas tables

-- tickets table
CREATE TABLE tickets (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    loja_id UUID NOT NULL REFERENCES lojas(id) ON DELETE RESTRICT,
    numero_senha TEXT NOT NULL,
    data_referencia DATE NOT NULL DEFAULT CURRENT_DATE,
    status TEXT NOT NULL DEFAULT 'ABERTO' CHECK (status IN ('ABERTO', 'FINALIZADO', 'CANCELADO')),
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finalizado_em TIMESTAMPTZ NULL,
    UNIQUE (loja_id, data_referencia, numero_senha)
);

-- ticket_pracas table
CREATE TABLE ticket_pracas (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    ticket_id UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    praca_id UUID NOT NULL REFERENCES pracas(id) ON DELETE RESTRICT,
    status TEXT NOT NULL DEFAULT 'PENDENTE' CHECK (status IN ('PENDENTE', 'PRONTO', 'CHAMADO', 'RETIRADO')),
    pronto_em TIMESTAMPTZ NULL,
    chamado_em TIMESTAMPTZ NULL,
    rechamado_em TIMESTAMPTZ NULL,
    retirado_em TIMESTAMPTZ NULL,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ticket_id, praca_id)
);

-- Indexes for performance
CREATE INDEX idx_tickets_loja_id ON tickets(loja_id);
CREATE INDEX idx_tickets_data_referencia ON tickets(data_referencia);
CREATE INDEX idx_tickets_status ON tickets(status);
CREATE INDEX idx_ticket_pracas_ticket_id ON ticket_pracas(ticket_id);
CREATE INDEX idx_ticket_pracas_praca_id ON ticket_pracas(praca_id);
CREATE INDEX idx_ticket_pracas_status ON ticket_pracas(status);

-- Trigger to update atualizado_em
CREATE TRIGGER update_tickets_atualizado_em
    BEFORE UPDATE ON tickets
    FOR EACH ROW EXECUTE FUNCTION update_atualizado_em();

CREATE TRIGGER update_ticket_pracas_atualizado_em
    BEFORE UPDATE ON ticket_pracas
    FOR EACH ROW EXECUTE FUNCTION update_atualizado_em();

-- +goose Down
-- Drop tickets and ticket_pracas tables

DROP TRIGGER IF EXISTS update_ticket_pracas_atualizado_em ON ticket_pracas;
DROP TRIGGER IF EXISTS update_tickets_atualizado_em ON tickets;

DROP TABLE IF EXISTS ticket_pracas;
DROP TABLE IF EXISTS tickets;