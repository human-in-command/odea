-- Automatic answers to cards: the card's confidences, stakes and project, the
-- human's thresholds (global on users, per project on repositories, each with
-- the time of its last change), and one auto_answers row per card.
-- Additive migration: single-transaction safe and idempotent. Existing rows keep
-- NULL: nothing is guessed for cards posted before this change.

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS confidences JSONB
        CHECK (confidences IS NULL OR jsonb_typeof(confidences) = 'array'),
    ADD COLUMN IF NOT EXISTS stakes TEXT
        CHECK (stakes IS NULL OR stakes IN (
            'none', 'access', 'publication', 'spending', 'deletion', 'max_level', 'other'
        )),
    ADD COLUMN IF NOT EXISTS project_id BIGINT REFERENCES repositories(id);

-- An absent global threshold means never; an absent project threshold means
-- "use the global one".
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS auto_answer_threshold TEXT
        CHECK (auto_answer_threshold IS NULL OR auto_answer_threshold IN (
            'never', 'from_95', 'from_90', 'from_80'
        )),
    ADD COLUMN IF NOT EXISTS auto_answer_threshold_set_at TIMESTAMPTZ;

ALTER TABLE repositories
    ADD COLUMN IF NOT EXISTS auto_answer_threshold TEXT
        CHECK (auto_answer_threshold IS NULL OR auto_answer_threshold IN (
            'never', 'from_95', 'from_90', 'from_80'
        )),
    ADD COLUMN IF NOT EXISTS auto_answer_threshold_set_at TIMESTAMPTZ;

-- One row at most per card. status moves held -> sent -> corrected; the domain
-- owns the transitions. "option" and "answer_message_id" (the message that
-- carries the automatic answer) stay NULL until a later lot fills them, in the
-- same transaction as the answer.
CREATE TABLE IF NOT EXISTS auto_answers (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    message_id   BIGINT NOT NULL UNIQUE REFERENCES messages(id),
    status       TEXT NOT NULL
                 CHECK (status IN ('held', 'sent', 'corrected')),
    option       INTEGER CHECK (option IS NULL OR option >= 0),
    answer_message_id BIGINT REFERENCES messages(id),
    planned_at   TIMESTAMPTZ NOT NULL,
    sent_at      TIMESTAMPTZ,
    corrected_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
