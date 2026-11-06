-- +goose Up
-- Create pracas table

CREATE TABLE pracas (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    loja_id UUID NOT NULL REFERENCES lojas(id) ON DELETE RESTRICT,
    nome TEXT NOT NULL,
    descricao TEXT,
    cor TEXT,
    ordem_exibicao INTEGER NOT NULL DEFAULT 0,
    ativa BOOLEAN NOT NULL DEFAULT true,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (loja_id, nome)
);

-- Index for performance
CREATE INDEX idx_pracas_loja_id ON pracas(loja_id);

-- Trigger to update atualizado_em
CREATE TRIGGER update_pracas_atualizado_em
    BEFORE UPDATE ON pracas
    FOR EACH ROW EXECUTE FUNCTION update_atualizado_em();

-- +goose Down
-- Drop pracas table

DROP TRIGGER IF EXISTS update_pracas_atualizado_em ON pracas;
DROP TABLE IF EXISTS pracas;