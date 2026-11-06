-- +goose Up
-- Create uuid-ossp extension for UUID generation
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- +goose Down
-- Drop uuid-ossp extension
DROP EXTENSION IF EXISTS "uuid-ossp";