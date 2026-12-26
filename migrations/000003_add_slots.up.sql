CREATE TABLE IF NOT EXISTS slots (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    challenge_id BIGINT NOT NULL REFERENCES challenges(id) ON DELETE CASCADE,
    subject_id BIGINT NULL REFERENCES subjects(id) ON DELETE RESTRICT,
    slot_type TEXT NOT NULL CHECK (slot_type IN ('study', 'test')),
    title TEXT NULL,
    max_duration_seconds INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'paused', 'completed', 'auto_closed')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at TIMESTAMPTZ NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paused_seconds INTEGER NOT NULL DEFAULT 0,
    active_seconds INTEGER NOT NULL DEFAULT 0,
    questions_attempted INTEGER NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slots_study_max_2h CHECK (
        slot_type <> 'study' OR (subject_id IS NOT NULL AND max_duration_seconds BETWEEN 60 AND 7200)
    ),
    CONSTRAINT slots_test_positive_duration CHECK (
        slot_type <> 'test' OR max_duration_seconds > 0
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_slots_one_active_per_user
    ON slots (user_id)
    WHERE status IN ('running', 'paused');

CREATE INDEX IF NOT EXISTS idx_slots_user_started
    ON slots (user_id, started_at);

CREATE TABLE IF NOT EXISTS study_pauses (
    id BIGSERIAL PRIMARY KEY,
    slot_id BIGINT NOT NULL REFERENCES slots(id) ON DELETE CASCADE,
    paused_at TIMESTAMPTZ NOT NULL,
    resumed_at TIMESTAMPTZ NULL,
    reason TEXT NOT NULL DEFAULT 'manual' CHECK (reason IN ('manual', 'connection_lost'))
);
