-- What a crew asked an agreement for: who asked, which seat or owner answers, what was
-- answered and what came of it. The gesture waits here, encrypted, until the answer (#3515).
-- A gesture that touches several crews asks them one after the other: each row follows the one before.
-- An invitation keeps the agreement it was made on, and when a first session was kept out.
-- Additive, idempotent, single transaction. No existing row is read or changed.

CREATE TABLE IF NOT EXISTS crew_agreements (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    crew_id             BIGINT NOT NULL REFERENCES crews(id),
    structure_id        BIGINT NOT NULL,
    version_number      INTEGER NOT NULL,
    gesture             TEXT NOT NULL CHECK (gesture IN ('open_thread', 'enter_thread', 'leave_thread', 'launch_session',
                            'close_thread', 'wake', 'rename_thread', 'reopen_thread')),
    seat_constraint     TEXT,
    thread_constraint   TEXT,
    thread_id           BIGINT REFERENCES threads(id) ON DELETE SET NULL,
    asker_session_id    BIGINT NOT NULL REFERENCES sessions(id),
    asker_seat_key      TEXT CHECK (length(asker_seat_key) BETWEEN 1 AND 40),
    approver_seat_key   TEXT CHECK (length(approver_seat_key) BETWEEN 1 AND 40),
    request             TEXT NOT NULL,
    why                 TEXT NOT NULL,
    answer_reason       TEXT,
    content_key_id      TEXT CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64),
    state               TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'accepted', 'refused', 'made', 'not_made')),
    answered_by_session BIGINT REFERENCES sessions(id),
    answered_by_user    BIGINT REFERENCES users(id),
    made_thread_id      BIGINT REFERENCES threads(id) ON DELETE SET NULL,
    made_wakeup_id      BIGINT REFERENCES wakeups(id) ON DELETE SET NULL,
    follows_id          BIGINT REFERENCES crew_agreements(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL,
    answered_at         TIMESTAMPTZ,
    CHECK (num_nonnulls(seat_constraint, thread_constraint) <= 1),
    CHECK (num_nonnulls(answered_by_session, answered_by_user) <= 1),
    CHECK (state <> 'refused' OR answer_reason IS NOT NULL OR answered_by_user IS NOT NULL),
    FOREIGN KEY (structure_id, version_number) REFERENCES structure_versions (structure_id, number)
);

CREATE INDEX IF NOT EXISTS ix_crew_agreements_pending
    ON crew_agreements (crew_id, approver_seat_key)
    WHERE state = 'pending';

CREATE INDEX IF NOT EXISTS ix_crew_agreements_crew
    ON crew_agreements (crew_id);

CREATE INDEX IF NOT EXISTS ix_crew_agreements_version
    ON crew_agreements (structure_id, version_number);

CREATE INDEX IF NOT EXISTS ix_crew_agreements_asker
    ON crew_agreements (asker_session_id);

CREATE INDEX IF NOT EXISTS ix_crew_agreements_thread
    ON crew_agreements (thread_id)
    WHERE thread_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_crew_agreements_answering_session
    ON crew_agreements (answered_by_session)
    WHERE answered_by_session IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_crew_agreements_answering_user
    ON crew_agreements (answered_by_user)
    WHERE answered_by_user IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_crew_agreements_made_thread
    ON crew_agreements (made_thread_id)
    WHERE made_thread_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_crew_agreements_made_wakeup
    ON crew_agreements (made_wakeup_id)
    WHERE made_wakeup_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_crew_agreements_follows
    ON crew_agreements (follows_id)
    WHERE follows_id IS NOT NULL;

ALTER TABLE pending_invitations
    ADD COLUMN IF NOT EXISTS agreement_id BIGINT REFERENCES crew_agreements(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS held_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS ix_pending_invitations_agreement
    ON pending_invitations (agreement_id)
    WHERE agreement_id IS NOT NULL;
