CREATE TABLE IF NOT EXISTS learning_plans (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'completed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS skills (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    learning_plan_id BIGINT NOT NULL REFERENCES learning_plans(id),
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS learning_exercises (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    skill_id BIGINT NOT NULL REFERENCES skills(id),
    kind VARCHAR(100),
    content TEXT NOT NULL,
    planned_for TIMESTAMPTZ NOT NULL,
    answer TEXT,
    answered_at TIMESTAMPTZ,
    score SMALLINT,
    note TEXT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS vocabulary (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    learning_plan_id BIGINT NOT NULL REFERENCES learning_plans(id),
    skill_id BIGINT REFERENCES skills(id),
    term VARCHAR(255) NOT NULL,
    translation VARCHAR(255) NOT NULL,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS vocabulary_reviews (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    vocabulary_id BIGINT NOT NULL REFERENCES vocabulary(id) ON DELETE CASCADE,
    planned_for TIMESTAMPTZ NOT NULL,
    score SMALLINT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- word card, filled by the agent before the word is practiced
ALTER TABLE vocabulary ADD COLUMN IF NOT EXISTS hint TEXT;
ALTER TABLE vocabulary ADD COLUMN IF NOT EXISTS syllables TEXT[]; -- shown set in display order

-- planned or done mode; NULL only on reviews created before modes.
-- pairs is retired and stays for old rows
ALTER TABLE vocabulary_reviews ADD COLUMN IF NOT EXISTS mode VARCHAR(20);
ALTER TABLE vocabulary_reviews DROP CONSTRAINT IF EXISTS vocabulary_reviews_mode_check;
UPDATE vocabulary_reviews SET mode = 'spelling' WHERE mode = 'write_term'; -- renamed
ALTER TABLE vocabulary_reviews ADD CONSTRAINT vocabulary_reviews_mode_check
    CHECK (mode IN ('flashcard', 'write_translation', 'syllables', 'spelling', 'exercise', 'pairs'));
