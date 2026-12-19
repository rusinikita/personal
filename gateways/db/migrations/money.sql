CREATE TABLE IF NOT EXISTS transactions (
    id               BIGSERIAL PRIMARY KEY,
    user_id          BIGINT NOT NULL,
    type             VARCHAR(10) NOT NULL,
    amount_original  DECIMAL(12,2) NOT NULL,
    currency         CHAR(3) NOT NULL,
    amount_eur       DECIMAL(12,2) NOT NULL,
    account          VARCHAR(100) NOT NULL,
    category         VARCHAR(255) NOT NULL DEFAULT '',
    merchant         VARCHAR(255) NOT NULL DEFAULT '',
    note             TEXT,
    original_description TEXT,
    idempotency_key  TEXT,
    transacted_at    TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT check_tx_type CHECK (type IN ('expense', 'income', 'transfer')),
    CONSTRAINT check_tx_amount_original CHECK (amount_original > 0),
    CONSTRAINT check_tx_amount_eur CHECK (amount_eur > 0),
    CONSTRAINT check_tx_currency_length CHECK (char_length(currency) = 3)
);

ALTER TABLE transactions ADD COLUMN IF NOT EXISTS idempotency_key TEXT;

CREATE INDEX IF NOT EXISTS idx_transactions_user_date ON transactions(user_id, transacted_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uq_transactions_user_account_idempotency_key ON transactions(user_id, account, idempotency_key) WHERE idempotency_key IS NOT NULL;


ALTER TABLE IF EXISTS budgets RENAME TO unused_budgets;
