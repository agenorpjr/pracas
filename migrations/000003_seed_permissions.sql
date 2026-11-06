-- +goose Up
-- Seed initial permissions

INSERT INTO permissoes (chave, descricao) VALUES
    ('empresa.gerenciar', 'Permite gerenciar empresas'),
    ('loja.gerenciar', 'Permite gerenciar lojas'),
    ('usuario.gerenciar', 'Permite gerenciar usuários'),
    ('praca.gerenciar', 'Permite gerenciar praças'),
    ('ticket.gerenciar', 'Permite gerenciar tickets'),
    ('ticket.operar', 'Permite operar tickets')
ON CONFLICT (chave) DO NOTHING;

-- +goose Down
-- Remove seeded permissions

DELETE FROM permissoes WHERE chave IN (
    'empresa.gerenciar',
    'loja.gerenciar',
    'usuario.gerenciar',
    'praca.gerenciar',
    'ticket.gerenciar',
    'ticket.operar'
);