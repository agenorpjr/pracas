-- +goose Up
INSERT INTO permissoes (chave, descricao)
VALUES ('painel.visualizar', 'Permite visualizar o painel de chamadas da loja')
ON CONFLICT (chave) DO NOTHING;

INSERT INTO papel_permissoes (papel_id, permissao_id)
SELECT p.id, perm.id
FROM papeis p
CROSS JOIN permissoes perm
WHERE p.nome = 'ADMIN' AND perm.chave = 'painel.visualizar'
ON CONFLICT (papel_id, permissao_id) DO NOTHING;

-- +goose Down
DELETE FROM papel_permissoes
WHERE permissao_id = (SELECT id FROM permissoes WHERE chave = 'painel.visualizar');
DELETE FROM permissoes WHERE chave = 'painel.visualizar';
