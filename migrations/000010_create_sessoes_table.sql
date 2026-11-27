-- +goose Up
-- Tabela de sessões para refresh tokens com revogação (JTI)
-- Permite invalidar sessões no servidor (logout, revogação admin, etc.)

CREATE TABLE sessoes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    usuario_id UUID NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    jti VARCHAR(255) NOT NULL UNIQUE,           -- JWT ID único para revogação
    refresh_token_hash VARCHAR(255) NOT NULL,   -- Hash do refresh token (bcrypt)
    user_agent TEXT,                            -- Para auditoria/debug
    ip VARCHAR(45),                             -- IPv4 ou IPv6
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expira_em TIMESTAMPTZ NOT NULL,             -- Expiração do refresh token (7 dias)
    revogada_em TIMESTAMPTZ,                    -- NULL = ativa, timestamp = revogada
    revogada_motivo VARCHAR(100)                -- 'logout', 'revogacao_admin', 'expiracao', 'rotacao'
);

-- Índice para buscar sessões ativas do usuário
CREATE INDEX idx_sessoes_usuario_ativa ON sessoes (usuario_id) WHERE revogada_em IS NULL;

-- Índice para limpeza de sessões expiradas
CREATE INDEX idx_sessoes_expira_em ON sessoes (expira_em);

-- Trigger para atualizar updated_at se necessário (não aplicável, só created_at)

-- +goose Down
DROP TABLE IF EXISTS sessoes;