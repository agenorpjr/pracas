-- +goose Up
-- Auditoria de ações sensíveis (5.18): login/logout, cancelamento de ticket e
-- criação/desativação de loja, praça e usuário.
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    empresa_id UUID REFERENCES empresas(id) ON DELETE SET NULL,
    usuario_id UUID REFERENCES usuarios(id) ON DELETE SET NULL,
    acao TEXT NOT NULL,
    recurso TEXT NOT NULL,
    recurso_id UUID,
    detalhes JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip TEXT,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_empresa_criado_em ON audit_logs (empresa_id, criado_em DESC);
CREATE INDEX idx_audit_logs_acao_criado_em ON audit_logs (acao, criado_em DESC);
CREATE INDEX idx_audit_logs_recurso ON audit_logs (recurso, recurso_id);

-- +goose Down
DROP TABLE IF EXISTS audit_logs;
