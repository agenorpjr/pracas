-- name: CreateSessao :one
INSERT INTO sessoes (usuario_id, jti, refresh_token_hash, user_agent, ip, expira_em)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, usuario_id, jti, refresh_token_hash, user_agent, ip, criado_em, expira_em, revogada_em, revogada_motivo;

-- name: GetSessaoByJTI :one
SELECT id, usuario_id, jti, refresh_token_hash, user_agent, ip, criado_em, expira_em, revogada_em, revogada_motivo
FROM sessoes
WHERE jti = $1;

-- name: GetSessoesByUsuario :many
SELECT id, usuario_id, jti, refresh_token_hash, user_agent, ip, criado_em, expira_em, revogada_em, revogada_motivo
FROM sessoes
WHERE usuario_id = $1
ORDER BY criado_em DESC
LIMIT $2 OFFSET $3;

-- name: RevogarSessao :exec
UPDATE sessoes
SET revogada_em = NOW(), revogada_motivo = $2
WHERE jti = $1;

-- name: RevogarTodasSessoesUsuario :exec
UPDATE sessoes
SET revogada_em = NOW(), revogada_motivo = 'revogacao_admin'
WHERE usuario_id = $1 AND revogada_em IS NULL;

-- name: DeleteSessoesExpiradas :exec
DELETE FROM sessoes
WHERE expira_em < NOW() OR revogada_em IS NOT NULL;