-- +goose Up
-- Create usuario_pracas table for explicit praça authorization

CREATE TABLE usuario_pracas (
    usuario_id UUID NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    praca_id   UUID NOT NULL REFERENCES pracas(id) ON DELETE CASCADE,
    criado_em  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (usuario_id, praca_id)
);

-- Index for reverse lookup (praca -> usuarios)
CREATE INDEX idx_usuario_pracas_praca_id ON usuario_pracas(praca_id);

-- Cross-company integrity: prevent linking usuario to praca of different empresa
-- Uses SELECT ... FOR UPDATE to lock parent rows and prevent concurrent races.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION check_usuario_praca_empresa()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    usuario_empresa_id UUID;
    praca_empresa_id UUID;
BEGIN
    -- Lock the usuario row so its empresa_id cannot change concurrently
    SELECT empresa_id INTO usuario_empresa_id
    FROM usuarios
    WHERE id = NEW.usuario_id
    FOR UPDATE;

    -- Lock the praca row (and its loja) so loja_id/empresa cannot change concurrently
    SELECT l.empresa_id INTO praca_empresa_id
    FROM pracas p
    JOIN lojas l ON l.id = p.loja_id
    WHERE p.id = NEW.praca_id
    FOR UPDATE;

    IF usuario_empresa_id IS NULL OR praca_empresa_id IS NULL THEN
        RAISE EXCEPTION 'usuario or praca not found';
    END IF;

    IF usuario_empresa_id != praca_empresa_id THEN
        RAISE EXCEPTION 'cannot link usuario and praca from different empresas';
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_usuario_pracas_empresa_check
    BEFORE INSERT OR UPDATE ON usuario_pracas
    FOR EACH ROW EXECUTE FUNCTION check_usuario_praca_empresa();

-- Integrity on parent table changes: REJECT changes that would create cross-empresa links
-- Do NOT auto-delete; preserve existing links and report error clearly.
-- Uses SELECT ... FOR UPDATE to lock related rows and prevent concurrent races.

-- Trigger on usuarios.empresa_id change: reject if any usuario_pracas link would become cross-empresa
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION check_usuario_empresa_change()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    invalid_links int;
    rec record;
BEGIN
    IF OLD.empresa_id IS DISTINCT FROM NEW.empresa_id THEN
        -- Lock all usuario_pracas for this usuario
        FOR rec IN
            SELECT up.praca_id
            FROM usuario_pracas up
            WHERE up.usuario_id = OLD.id
            FOR UPDATE
        LOOP
            -- Lock the praca and its loja to read current empresa_id
            PERFORM l.empresa_id
            FROM pracas p
            JOIN lojas l ON l.id = p.loja_id
            WHERE p.id = rec.praca_id
            FOR UPDATE;

            -- Count links that would become cross-empresa
            SELECT COUNT(*) INTO invalid_links
            FROM usuario_pracas up2
            JOIN pracas p2 ON p2.id = up2.praca_id
            JOIN lojas l2 ON l2.id = p2.loja_id
            WHERE up2.usuario_id = OLD.id
              AND l2.empresa_id != NEW.empresa_id;
        END LOOP;

        IF invalid_links > 0 THEN
            RAISE EXCEPTION
                'cannot change empresa_id of usuario %: % usuario_pracas link(s) would become cross-empresa',
                OLD.id, invalid_links;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_usuarios_empresa_change
    BEFORE UPDATE OF empresa_id ON usuarios
    FOR EACH ROW EXECUTE FUNCTION check_usuario_empresa_change();

-- Trigger on pracas.loja_id change: reject if any usuario_pracas link would become cross-empresa
-- Change of loja within same empresa is allowed (not cross-empresa)
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION check_praca_loja_change()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    invalid_links int;
    nova_empresa_id UUID;
    rec record;
BEGIN
    IF OLD.loja_id IS DISTINCT FROM NEW.loja_id THEN
        -- Lock the praca row
        PERFORM 1 FROM pracas WHERE id = OLD.id FOR UPDATE;

        -- Get empresa_id of the new loja (lock the loja row too)
        SELECT empresa_id INTO nova_empresa_id
        FROM lojas
        WHERE id = NEW.loja_id
        FOR UPDATE;

        -- Lock all usuario_pracas for this praca
        FOR rec IN
            SELECT up.usuario_id
            FROM usuario_pracas up
            WHERE up.praca_id = OLD.id
            FOR UPDATE
        LOOP
            -- Lock the usuario row to read its empresa_id
            PERFORM u.empresa_id
            FROM usuarios u
            WHERE u.id = rec.usuario_id
            FOR UPDATE;
        END LOOP;

        -- Count links that would become cross-empresa
        SELECT COUNT(*) INTO invalid_links
        FROM usuario_pracas up
        JOIN usuarios u ON u.id = up.usuario_id
        WHERE up.praca_id = OLD.id
          AND u.empresa_id != nova_empresa_id;

        IF invalid_links > 0 THEN
            RAISE EXCEPTION
                'cannot change loja_id of praca %: % usuario_pracas link(s) would become cross-empresa',
                OLD.id, invalid_links;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_pracas_loja_change
    BEFORE UPDATE OF loja_id ON pracas
    FOR EACH ROW EXECUTE FUNCTION check_praca_loja_change();

-- Trigger on lojas.empresa_id change: reject if any usuario_pracas link would become cross-empresa
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION check_loja_empresa_change()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    invalid_links int;
    rec record;
BEGIN
    IF OLD.empresa_id IS DISTINCT FROM NEW.empresa_id THEN
        -- Lock the loja row
        PERFORM 1 FROM lojas WHERE id = OLD.id FOR UPDATE;

        -- Lock all pracas in this loja
        FOR rec IN
            SELECT p.id
            FROM pracas p
            WHERE p.loja_id = OLD.id
            FOR UPDATE
        LOOP
            -- Lock all usuario_pracas for each praca
            PERFORM 1
            FROM usuario_pracas up
            WHERE up.praca_id = rec.id
            FOR UPDATE;
        END LOOP;

        -- Count links that would become cross-empresa
        SELECT COUNT(*) INTO invalid_links
        FROM usuario_pracas up
        JOIN pracas p ON p.id = up.praca_id
        WHERE p.loja_id = OLD.id
          AND EXISTS (
            SELECT 1 FROM usuarios u
            WHERE u.id = up.usuario_id
              AND u.empresa_id != NEW.empresa_id
          );

        IF invalid_links > 0 THEN
            RAISE EXCEPTION
                'cannot change empresa_id of loja %: % usuario_pracas link(s) would become cross-empresa',
                OLD.id, invalid_links;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_lojas_empresa_change
    BEFORE UPDATE OF empresa_id ON lojas
    FOR EACH ROW EXECUTE FUNCTION check_loja_empresa_change();

-- +goose Down
-- Drop usuario_pracas table

DROP TRIGGER IF EXISTS trg_lojas_empresa_change ON lojas;
DROP FUNCTION IF EXISTS check_loja_empresa_change();

DROP TRIGGER IF EXISTS trg_pracas_loja_change ON pracas;
DROP FUNCTION IF EXISTS check_praca_loja_change();

DROP TRIGGER IF EXISTS trg_usuarios_empresa_change ON usuarios;
DROP FUNCTION IF EXISTS check_usuario_empresa_change();

DROP TRIGGER IF EXISTS trg_usuario_pracas_empresa_check ON usuario_pracas;
DROP FUNCTION IF EXISTS check_usuario_praca_empresa();
DROP TABLE IF EXISTS usuario_pracas;