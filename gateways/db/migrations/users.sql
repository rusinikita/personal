CREATE TABLE IF NOT EXISTS users (
    id            BIGINT PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    settings      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (jsonb_typeof(settings) = 'object')
);

UPDATE users SET settings = settings - 'max_achievements' WHERE settings ? 'max_achievements';
