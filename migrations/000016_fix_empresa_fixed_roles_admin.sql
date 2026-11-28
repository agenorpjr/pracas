-- +goose Up
-- Recria a função do trigger de papéis fixos para incluir o papel ADMIN.
-- Em alguns ambientes a versão aplicada criava apenas OPERADOR/PAINEL, então
-- empresas novas ficavam sem ADMIN. A função é idempotente (CREATE OR REPLACE
-- + ON CONFLICT), segura para bancos que já têm a versão correta.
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
        IF empresa_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, empresa_gerenciar_perm) ON CONFLICT DO NOTHING;
        END IF;
        IF loja_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, loja_gerenciar_perm) ON CONFLICT DO NOTHING;
        END IF;
        IF usuario_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, usuario_gerenciar_perm) ON CONFLICT DO NOTHING;
        END IF;
        IF praca_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, praca_gerenciar_perm) ON CONFLICT DO NOTHING;
        END IF;
        IF ticket_gerenciar_perm IS NOT NULL THEN
            INSERT INTO papel_permissoes (papel_id, permissao_id)
                VALUES (admin_role, ticket_gerenciar_perm) ON CONFLICT DO NOTHING;
        END IF;
    END IF;

    -- OPERADOR role
    INSERT INTO papeis (empresa_id, nome) VALUES (NEW.id, 'OPERADOR')
        ON CONFLICT (empresa_id, nome) DO NOTHING;
    SELECT id INTO operador_role FROM papeis WHERE empresa_id = NEW.id AND nome = 'OPERADOR';

    IF operador_role IS NOT NULL AND ticket_operar_perm IS NOT NULL THEN
        INSERT INTO papel_permissoes (papel_id, permissao_id)
            VALUES (operador_role, ticket_operar_perm) ON CONFLICT DO NOTHING;
    END IF;

    -- PAINEL role
    INSERT INTO papeis (empresa_id, nome) VALUES (NEW.id, 'PAINEL')
        ON CONFLICT (empresa_id, nome) DO NOTHING;
    SELECT id INTO painel_role FROM papeis WHERE empresa_id = NEW.id AND nome = 'PAINEL';

    IF painel_role IS NOT NULL AND painel_visualizar_perm IS NOT NULL THEN
        INSERT INTO papel_permissoes (papel_id, permissao_id)
            VALUES (painel_role, painel_visualizar_perm) ON CONFLICT DO NOTHING;
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- Backfill: garante o papel ADMIN (e permissões) para empresas existentes.
INSERT INTO papeis (empresa_id, nome)
SELECT e.id, 'ADMIN'
FROM empresas e
WHERE NOT EXISTS (
    SELECT 1 FROM papeis p WHERE p.empresa_id = e.id AND p.nome = 'ADMIN'
)
ON CONFLICT (empresa_id, nome) DO NOTHING;

INSERT INTO papel_permissoes (papel_id, permissao_id)
SELECT p.id, pr.id
FROM papeis p
CROSS JOIN LATERAL (
    SELECT id FROM permissoes
    WHERE chave IN ('empresa.gerenciar', 'loja.gerenciar', 'usuario.gerenciar', 'praca.gerenciar', 'ticket.gerenciar')
) pr
WHERE p.nome = 'ADMIN'
AND NOT EXISTS (
    SELECT 1 FROM papel_permissoes pp
    WHERE pp.papel_id = p.id AND pp.permissao_id = pr.id
)
ON CONFLICT DO NOTHING;

-- +goose Down
-- Sem reversão: a versão anterior não criava o papel ADMIN. Manter a correta.
SELECT 1;
