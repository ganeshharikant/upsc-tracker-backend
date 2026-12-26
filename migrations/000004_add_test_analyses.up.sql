CREATE TABLE IF NOT EXISTS test_analyses (
    slot_id BIGINT PRIMARY KEY REFERENCES slots(id) ON DELETE CASCADE,
    total_questions INTEGER NULL,
    correct_count INTEGER NULL,
    incorrect_count INTEGER NULL,
    unattempted_count INTEGER NULL,
    marks_obtained NUMERIC(6, 2) NULL,
    mistake_categories JSONB NOT NULL DEFAULT '[]'::jsonb,
    notes TEXT NULL,
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
