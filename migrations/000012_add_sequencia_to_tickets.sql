-- +goose Up
-- Add sequencia column to tickets for O(1) sequence generation

ALTER TABLE tickets ADD COLUMN sequencia INT;

-- Create unique index for loja_id + data_referencia + sequencia
CREATE UNIQUE INDEX idx_tickets_loja_data_sequencia ON tickets (loja_id, data_referencia, sequencia);

-- Backfill existing tickets with sequential numbers per loja/data
WITH numbered AS (
    SELECT id,
           ROW_NUMBER() OVER (PARTITION BY loja_id, data_referencia ORDER BY criado_em, id) as seq
    FROM tickets
)
UPDATE tickets t
SET sequencia = n.seq
FROM numbered n
WHERE t.id = n.id;

-- Make sequencia NOT NULL after backfill
ALTER TABLE tickets ALTER COLUMN sequencia SET NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_tickets_loja_data_sequencia;
ALTER TABLE tickets DROP COLUMN IF EXISTS sequencia;