-- +goose Up
-- Create fixed roles (ADMIN, OPERADOR, PAINEL) per empresa with automatic creation trigger

-- Grant painel.visualizar permission
INSERT INTO permissoes (chave, descricao) VALUES
    ('painel.visualizar', 'Permite visualizar o painel público')
ON CONFLICT (chave) DO NOTHING;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION create_empresa_fixed_roles()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    admin_role UUID;
    operador_role UUID;
    painel_role UUID;
    ticket_operar_perm UUID;
    painel_visualizar_perm UUID;
    empresa_gerenciar_perm UUID;
    loja_gerenciar_perm UUID;
    usuario_gerenciar_perm UUID;
    praca_gerenciar_perm UUID;
    ticket_gerenciar_perm UUID;
BEGIN
    SELECT id INTO ticket_operar_perm FROM permissoes WHERE chave = 'ticket.operar';
    SELECT id INTO painel_visualizar_perm FROM permissoes WHERE chave = 'painel.visualizar';
    SELECT id INTO empresa_gerenciar_perm FROM permissoes WHERE chave = 'empresa.gerenciar';
    SELECT id INTO loja_gerenciar_perm FROM permissoes WHERE chave = 'loja.gerenciar';
    SELECT id INTO usuario_gerenciar_perm FROM permissoes WHERE chave = 'usuario.gerenciar';
    SELECT id INTO praca_gerenciar_perm FROM permissoes WHERE chave = 'praca.gerenciar';
    SELECT id INTO ticket_gerenciar_perm FROM permissoes WHERE chave = 'ticket.gerenciar';

    -- ADMIN role (global - all management permissions)
    INSERT INTO papeis (empresa_id, nome) VALUES (NEW.id, 'ADMIN')
        ON CONFLICT (empresa_id, nome) DO NOTHING;
    SELECT id INTO admin_role FROM papeis WHERE empresa_id = NEW.id AND nome = 'ADMIN';

    IF admin_role IS NOT NULL THEN
        -- Grant all management permissions to ADMIN (global scope)
        IF empresa_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, empresa_gerenciar_perm)
                ON CONFLICT DO NOTHING;
        END IF;
        IF loja_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, loja_gerenciar_perm)
                ON CONFLICT DO NOTHING;
        END IF;
        IF usuario_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, usuario_gerenciar_perm)
                ON CONFLICT DO NOTHING;
        END IF;
        IF praca_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, praca_gerenciar_perm)
                ON CONFLICT DO NOTHING;
        END IF;
        IF ticket_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, ticket_gerenciar_perm)
                ON CONFLICT DO NOTHING;
        END IF;
    END IF;

    -- OPERADOR role
    INSERT INTO papeis (empresa_id, nome) VALUES (NEW.id, 'OPERADOR')
        ON CONFLICT (empresa_id, nome) DO NOTHING;
    SELECT id INTO operador_role FROM papeis WHERE empresa_id = NEW.id AND nome = 'OPERADOR';

    IF operador_role IS NOT NULL AND ticket_operar_perm IS NOT NULL THEN
        INSERT INTO papel_permissoes (papel_id, permissao_id)
            VALUES (operador_role, ticket_operar_perm)
            ON CONFLICT DO NOTHING;
    END IF;

    -- PAINEL role
    INSERT INTO papeis (empresa_id, nome) VALUES (NEW.id, 'PAINEL')
        ON CONFLICT (empresa_id, nome) DO NOTHING;
    SELECT id INTO painel_role FROM papeis WHERE empresa_id = NEW.id AND nome = 'PAINEL';

    IF painel_role IS NOT NULL AND painel_visualizar_perm IS NOT NULL THEN
        INSERT INTO papel_permissoes (papel_id, permissao_id)
            VALUES (painel_role, painel_visualizar_perm)
            ON CONFLICT DO NOTHING;
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- Trigger to auto-create fixed roles when a new empresa is created
CREATE TRIGGER on_empresa_created
    AFTER INSERT ON empresas
    FOR EACH ROW EXECUTE FUNCTION create_empresa_fixed_roles();

-- Backfill: create fixed roles for existing empresas
INSERT INTO papeis (empresa_id, nome)
SELECT e.id, 'ADMIN'
FROM empresas e
WHERE NOT EXISTS (
    SELECT 1 FROM papeis p WHERE p.empresa_id = e.id AND p.nome = 'ADMIN'
)
ON CONFLICT (empresa_id, nome) DO NOTHING;

INSERT INTO papeis (empresa_id, nome)
SELECT e.id, 'OPERADOR'
FROM empresas e
WHERE NOT EXISTS (
    SELECT 1 FROM papeis p WHERE p.empresa_id = e.id AND p.nome = 'OPERADOR'
)
ON CONFLICT (empresa_id, nome) DO NOTHING;

INSERT INTO papeis (empresa_id, nome)
SELECT e.id, 'PAINEL'
FROM empresas e
WHERE NOT EXISTS (
    SELECT 1 FROM papeis p WHERE p.empresa_id = e.id AND p.nome = 'PAINEL'
)
ON CONFLICT (empresa_id, nome) DO NOTHING;

-- Link all management permissions to ADMIN role
INSERT INTO papel_permissoes (papel_id, permissao_id)
SELECT p.id, pr.id
FROM papeis p
CROSS JOIN LATERAL (SELECT id FROM permissoes WHERE chave IN ('empresa.gerenciar', 'loja.gerenciar', 'usuario.gerenciar', 'praca.gerenciar', 'ticket.gerenciar')) pr
WHERE p.nome = 'ADMIN'
AND NOT EXISTS (
    SELECT 1 FROM papel_permissoes pp
    WHERE pp.papel_id = p.id AND pp.permissao_id = pr.id
)
ON CONFLICT DO NOTHING;

-- Link ticket.operar to OPERADOR role
INSERT INTO papel_permissoes (papel_id, permissao_id)
SELECT p.id, pr.id
FROM papeis p
CROSS JOIN LATERAL (SELECT id FROM permissoes WHERE chave = 'ticket.operar') pr
WHERE p.nome = 'OPERADOR'
AND NOT EXISTS (
    SELECT 1 FROM papel_permissoes pp
    WHERE pp.papel_id = p.id AND pp.permissao_id = pr.id
)
ON CONFLICT DO NOTHING;

-- Link painel.visualizar to PAINEL role
INSERT INTO papel_permissoes (papel_id, permissao_id)
SELECT p.id, pr.id
FROM papeis p
CROSS JOIN LATERAL (SELECT id FROM permissoes WHERE chave = 'painel.visualizar') pr
WHERE p.nome = 'PAINEL'
AND NOT EXISTS (
    SELECT 1 FROM papel_permissoes pp
    WHERE pp.papel_id = p.id AND pp.permissao_id = pr.id
)
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TRIGGER IF EXISTS on_empresa_created ON empresas;
DROP FUNCTION IF EXISTS create_empresa_fixed_roles();

DELETE FROM papel_permissoes WHERE papel_id IN (
    SELECT p.id FROM papeis p WHERE p.nome IN ('OPERADOR', 'PAINEL')
);
DELETE FROM papeis WHERE nome IN ('OPERADOR', 'PAINEL');

DELETE FROM permissoes WHERE chave = 'painel.visualizar';
