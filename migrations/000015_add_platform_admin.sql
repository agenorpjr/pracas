-- +goose Up
-- Super-admin de plataforma (cross-tenant): cria empresas e o admin de cada
-- empresa. É um flag global no usuário, independente do papel ADMIN por
-- empresa. Não substitui o ADMIN de cada tenant.
ALTER TABLE usuarios ADD COLUMN is_platform_admin BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX idx_usuarios_platform_admin
    ON usuarios (is_platform_admin)
    WHERE is_platform_admin;

-- +goose Down
DROP INDEX IF EXISTS idx_usuarios_platform_admin;
ALTER TABLE usuarios DROP COLUMN IF EXISTS is_platform_admin;
