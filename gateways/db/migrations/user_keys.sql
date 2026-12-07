CREATE TABLE IF NOT EXISTS user_keys (
    user_id    BIGINT PRIMARY KEY,
    secret     BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
