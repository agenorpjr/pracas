-- +goose Up
-- Create core tables for multi-tenant SaaS

-- empresas table
CREATE TABLE empresas (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    nome VARCHAR(255) NOT NULL,
    cnpj VARCHAR(18) NOT NULL UNIQUE,
    ativo BOOLEAN NOT NULL DEFAULT true,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- lojas table
CREATE TABLE lojas (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    empresa_id UUID NOT NULL REFERENCES empresas(id) ON DELETE RESTRICT,
    nome VARCHAR(255) NOT NULL,
    codigo VARCHAR(50) NOT NULL,
    ativo BOOLEAN NOT NULL DEFAULT true,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (empresa_id, codigo)
);

-- usuarios table
CREATE TABLE usuarios (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    empresa_id UUID NOT NULL REFERENCES empresas(id) ON DELETE RESTRICT,
    loja_id UUID REFERENCES lojas(id) ON DELETE SET NULL,
    nome VARCHAR(255) NOT NULL,
    email VARCHAR(255) NOT NULL,
    senha_hash VARCHAR(255) NOT NULL,
    ativo BOOLEAN NOT NULL DEFAULT true,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (empresa_id, email)
);

-- papeis table
CREATE TABLE papeis (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    empresa_id UUID NOT NULL REFERENCES empresas(id) ON DELETE RESTRICT,
    nome VARCHAR(100) NOT NULL,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (empresa_id, nome)
);

-- permissoes table
CREATE TABLE permissoes (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    chave VARCHAR(100) NOT NULL UNIQUE,
    descricao TEXT,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- papel_permissoes table (many-to-many)
CREATE TABLE papel_permissoes (
    papel_id UUID NOT NULL REFERENCES papeis(id) ON DELETE CASCADE,
    permissao_id UUID NOT NULL REFERENCES permissoes(id) ON DELETE CASCADE,
    PRIMARY KEY (papel_id, permissao_id)
);

-- usuario_papeis table (many-to-many with loja scope)
-- loja_id NULL = papel global (empresa toda); loja_id NOT NULL = papel escopado na loja
-- Unicidade: um usuário não pode ter o mesmo papel global e escopado, nem duplicado na mesma loja
CREATE TABLE usuario_papeis (
    usuario_id UUID NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    papel_id UUID NOT NULL REFERENCES papeis(id) ON DELETE CASCADE,
    loja_id UUID REFERENCES lojas(id) ON DELETE CASCADE,
    PRIMARY KEY (usuario_id, papel_id)
);

-- Papel global (loja_id IS NULL): único por (usuario_id, papel_id)
CREATE UNIQUE INDEX idx_usuario_papeis_global
    ON usuario_papeis (usuario_id, papel_id)
    WHERE loja_id IS NULL;

-- Papel escopado (loja_id NOT NULL): único por (usuario_id, papel_id, loja_id)
CREATE UNIQUE INDEX idx_usuario_papeis_scoped
    ON usuario_papeis (usuario_id, papel_id, loja_id)
    WHERE loja_id IS NOT NULL;

-- Indexes for performance
CREATE INDEX idx_lojas_empresa_id ON lojas(empresa_id);
CREATE INDEX idx_usuarios_empresa_id ON usuarios(empresa_id);
CREATE INDEX idx_usuarios_loja_id ON usuarios(loja_id);
CREATE INDEX idx_usuarios_email ON usuarios(email);
CREATE INDEX idx_papeis_empresa_id ON papeis(empresa_id);
CREATE INDEX idx_usuario_papeis_usuario_id ON usuario_papeis(usuario_id);
CREATE INDEX idx_usuario_papeis_papel_id ON usuario_papeis(papel_id);
CREATE INDEX idx_usuario_papeis_loja_id ON usuario_papeis(loja_id);

-- Trigger to update atualizado_em
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION update_atualizado_em()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    NEW.atualizado_em = NOW();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER update_empresas_atualizado_em
    BEFORE UPDATE ON empresas
    FOR EACH ROW EXECUTE FUNCTION update_atualizado_em();

CREATE TRIGGER update_lojas_atualizado_em
    BEFORE UPDATE ON lojas
    FOR EACH ROW EXECUTE FUNCTION update_atualizado_em();

CREATE TRIGGER update_usuarios_atualizado_em
    BEFORE UPDATE ON usuarios
    FOR EACH ROW EXECUTE FUNCTION update_atualizado_em();

-- +goose Down
-- Drop core tables

DROP TRIGGER IF EXISTS update_usuarios_atualizado_em ON usuarios;
DROP TRIGGER IF EXISTS update_lojas_atualizado_em ON lojas;
DROP TRIGGER IF EXISTS update_empresas_atualizado_em ON empresas;
DROP FUNCTION IF EXISTS update_atualizado_em();

DROP INDEX IF EXISTS idx_usuario_papeis_scoped;
DROP INDEX IF EXISTS idx_usuario_papeis_global;
DROP TABLE IF EXISTS usuario_papeis;
DROP TABLE IF EXISTS papel_permissoes;
DROP TABLE IF EXISTS permissoes;
DROP TABLE IF EXISTS papeis;
DROP TABLE IF EXISTS usuarios;
DROP TABLE IF EXISTS lojas;
DROP TABLE IF EXISTS empresas;