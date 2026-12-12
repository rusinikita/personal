-- Named z_planning.sql (not planning.sql) so ApplyMigrations, which runs every
-- *.sql file in alphabetical order, applies it after progress.sql and
-- z_ideas.sql — plan_blocks has real FKs to activities, steps, ideas and
-- activity_progress (see docs/functions/planning-spec.md).
CREATE TABLE IF NOT EXISTS plans (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    focus TEXT NOT NULL CHECK (focus <> ''),
    ends_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT check_plan_period CHECK (ends_at >= created_at)
);

CREATE TABLE IF NOT EXISTS plan_blocks (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    plan_id BIGINT NOT NULL,
    position INT NOT NULL,
    activity_id BIGINT NOT NULL,
    step_id BIGINT,
    idea_id BIGINT,
    title TEXT NOT NULL CHECK (title <> ''),
    priority VARCHAR(20) NOT NULL CHECK (priority IN ('vital', 'important', 'optional')),
    progress_point_id BIGINT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT fk_plan_block_plan FOREIGN KEY (plan_id) REFERENCES plans(id) ON DELETE CASCADE,
    CONSTRAINT fk_plan_block_activity FOREIGN KEY (activity_id) REFERENCES activities(id) ON DELETE CASCADE,
    CONSTRAINT fk_plan_block_step FOREIGN KEY (step_id) REFERENCES steps(id) ON DELETE SET NULL,
    CONSTRAINT fk_plan_block_idea FOREIGN KEY (idea_id) REFERENCES ideas(id),
    CONSTRAINT fk_plan_block_point FOREIGN KEY (progress_point_id) REFERENCES activity_progress(id) ON DELETE SET NULL
);

-- Block types: how blocks are laid out in time (duration, weekly window,
-- daily limit in the schedule JSONB). Blocks made before types keep type_id
-- NULL and get no time.
CREATE TABLE IF NOT EXISTS plan_block_types (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    name TEXT NOT NULL CHECK (name <> ''),
    schedule JSONB NOT NULL CHECK (jsonb_typeof(schedule) = 'object'),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uq_plan_block_type_name UNIQUE (user_id, name)
);

ALTER TABLE plan_blocks ADD COLUMN IF NOT EXISTS type_id BIGINT REFERENCES plan_block_types(id) ON DELETE SET NULL;

-- Optional time bounds of a block inside its type's window.
ALTER TABLE plan_blocks ADD COLUMN IF NOT EXISTS not_before TIMESTAMP;
ALTER TABLE plan_blocks ADD COLUMN IF NOT EXISTS not_after TIMESTAMP;
