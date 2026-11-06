-- +goose Up
-- Fix usuario_papeis: trocar PK composta por coluna surrogate id UUID.
--
-- Motivo: a PK original (usuario_id, papel_id) impedia que o mesmo usuário
-- recebesse o mesmo papel em lojas diferentes. Com a nova PK em `id`, os
-- dois índices únicos parciais passam a ser a única garantia de unicidade:
--   - global:  único por (usuario_id, papel_id) quando loja_id IS NULL
--   - escopo:  único por (usuario_id, papel_id, loja_id) quando loja_id IS NOT NULL
--
-- Isso permite que um usuário tenha o mesmo papel vinculado a múltiplas
-- lojas distintas, bem como ter o mesmo papel tanto no escopo global quanto
-- em uma loja específica.

-- Step 1: drop existing partial unique indexes (they reference the old PK columns only)
DROP INDEX IF EXISTS idx_usuario_papeis_scoped;
DROP INDEX IF EXISTS idx_usuario_papeis_global;

-- Step 2: drop old composite PK
ALTER TABLE usuario_papeis DROP CONSTRAINT IF EXISTS usuario_papeis_pkey;

-- Step 3: add surrogate id column as new primary key
ALTER TABLE usuario_papeis ADD COLUMN id UUID NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE usuario_papeis ADD CONSTRAINT usuario_papeis_pkey PRIMARY KEY (id);

-- Step 4: create partial unique index for global roles (loja_id IS NULL)
CREATE UNIQUE INDEX idx_usuario_papeis_global
    ON usuario_papeis (usuario_id, papel_id)
    WHERE loja_id IS NULL;

-- Step 5: create partial unique index for scoped roles (loja_id IS NOT NULL)
CREATE UNIQUE INDEX idx_usuario_papeis_scoped
    ON usuario_papeis (usuario_id, papel_id, loja_id)
    WHERE loja_id IS NOT NULL;


-- +goose Down
-- Reverse: remove surrogate id, restore composite PK.
-- This restores compatibility with the state before migration 000007.

-- Step 1: drop partial unique indexes
DROP INDEX IF EXISTS idx_usuario_papeis_scoped;
DROP INDEX IF EXISTS idx_usuario_papeis_global;

-- Step 2: drop new PK (id column)
ALTER TABLE usuario_papeis DROP CONSTRAINT IF EXISTS usuario_papeis_pkey;

-- Step 3: drop surrogate id column (CASCADE drops any dependent objects;
-- there are none by design, but CASCADE ensures clean removal)
ALTER TABLE usuario_papeis DROP COLUMN IF EXISTS id CASCADE;

-- Step 4: restore original composite PK
ALTER TABLE usuario_papeis ADD CONSTRAINT usuario_papeis_pkey
    PRIMARY KEY (usuario_id, papel_id);
