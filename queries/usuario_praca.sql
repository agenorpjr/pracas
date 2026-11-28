-- name: CreateUsuarioPraca :exec
INSERT INTO usuario_pracas (usuario_id, praca_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteUsuarioPraca :exec
DELETE FROM usuario_pracas
WHERE usuario_id = $1 AND praca_id = $2;

-- name: DeleteUsuarioPracasByUsuario :exec
-- Remove todos os vínculos de praça de um usuário (usado ao reatribuir
-- loja/papel ou ao trocar as praças autorizadas de um operador).
DELETE FROM usuario_pracas
WHERE usuario_id = $1;

-- name: GetUsuarioPraca :one
SELECT usuario_id, praca_id, criado_em
FROM usuario_pracas
WHERE usuario_id = $1 AND praca_id = $2;

-- name: ListPracasByUsuario :many
SELECT p.id, p.loja_id, p.nome, p.descricao, p.cor, p.ordem_exibicao, p.ativa, p.criado_em, p.atualizado_em
FROM pracas p
JOIN usuario_pracas up ON up.praca_id = p.id
WHERE up.usuario_id = $1
ORDER BY p.ordem_exibicao, p.nome;

-- name: ListUsuariosByPraca :many
SELECT u.id, u.empresa_id, u.loja_id, u.nome, u.email, u.ativo, u.criado_em, u.atualizado_em
FROM usuarios u
JOIN usuario_pracas up ON up.usuario_id = u.id
WHERE up.praca_id = $1
ORDER BY u.nome;

-- name: CheckUsuarioPraca :one
SELECT EXISTS(
    SELECT 1 FROM usuario_pracas
    WHERE usuario_id = $1 AND praca_id = $2
) as exists;

-- name: CountUsuarioPracas :one
SELECT COUNT(*) FROM usuario_pracas WHERE usuario_id = $1;

-- name: ListUsuarioPracasWithDetails :many
SELECT
    up.usuario_id,
    up.praca_id,
    up.criado_em as vinculado_em,
    p.nome as praca_nome,
    p.loja_id,
    l.nome as loja_nome,
    l.empresa_id
FROM usuario_pracas up
JOIN pracas p ON p.id = up.praca_id
JOIN lojas l ON l.id = p.loja_id
WHERE up.usuario_id = $1
ORDER BY l.nome, p.ordem_exibicao, p.nome;