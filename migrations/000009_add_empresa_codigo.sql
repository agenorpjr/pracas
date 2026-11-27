-- +goose Up
-- Identificador público da empresa (tenant) usado no login multi-tenant.
-- Aditiva: a coluna nasce nula, é preenchida por backfill e só então vira NOT NULL.

ALTER TABLE empresas ADD COLUMN codigo VARCHAR(50);

-- Backfill: slug do nome (minúsculo, apenas [a-z0-9-]).
UPDATE empresas
SET codigo = NULLIF(trim(both '-' from lower(regexp_replace(nome, '[^a-zA-Z0-9]+', '-', 'g'))), '');

UPDATE empresas
SET codigo = 'empresa'
WHERE codigo IS NULL;

-- Desambigua slugs repetidos anexando um sufixo curto e estável (id).
WITH duplicadas AS (
    SELECT id, codigo, row_number() OVER (PARTITION BY codigo ORDER BY criado_em, id) AS rn
    FROM empresas
)
UPDATE empresas e
SET codigo = e.codigo || '-' || left(e.id::text, 8)
FROM duplicadas d
WHERE d.id = e.id AND d.rn > 1;

ALTER TABLE empresas ALTER COLUMN codigo SET NOT NULL;

-- Busca case-insensitive no login.
CREATE UNIQUE INDEX idx_empresas_codigo ON empresas (lower(codigo));

-- Gera o código automaticamente quando não informado, mantendo compatibilidade
-- com os fluxos existentes de criação de empresa.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_empresa_codigo()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    base TEXT;
BEGIN
    IF NEW.codigo IS NULL OR btrim(NEW.codigo) = '' THEN
        base := NULLIF(trim(both '-' from lower(regexp_replace(NEW.nome, '[^a-zA-Z0-9]+', '-', 'g'))), '');
        IF base IS NULL THEN
            base := 'empresa';
        END IF;
        NEW.codigo := base;
        IF EXISTS (SELECT 1 FROM empresas WHERE lower(codigo) = lower(NEW.codigo)) THEN
            NEW.codigo := base || '-' || left(NEW.id::text, 8);
        END IF;
    ELSE
        NEW.codigo := lower(btrim(NEW.codigo));
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_empresas_codigo
    BEFORE INSERT ON empresas
    FOR EACH ROW EXECUTE FUNCTION set_empresa_codigo();

-- +goose Down
DROP TRIGGER IF EXISTS trg_empresas_codigo ON empresas;
DROP FUNCTION IF EXISTS set_empresa_codigo();
DROP INDEX IF EXISTS idx_empresas_codigo;
ALTER TABLE empresas DROP COLUMN IF EXISTS codigo;
