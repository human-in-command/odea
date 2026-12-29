-- Add content_key_id columns and key-id CHECK constraints on document and deck
-- tables, and update choice JSONB CHECK constraints so encrypted payloads are
-- stored as sealed JSON strings while plain rows keep array validation (#1843).
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE documents
    DROP CONSTRAINT IF EXISTS documents_content_key_id_check;

ALTER TABLE documents
    ADD CONSTRAINT documents_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE blocks
    DROP CONSTRAINT IF EXISTS blocks_content_key_id_check;

ALTER TABLE blocks
    ADD CONSTRAINT blocks_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE blocks
    DROP CONSTRAINT IF EXISTS blocks_choices_check;

ALTER TABLE blocks
    ADD CONSTRAINT blocks_choices_check
    CHECK (
        choices IS NULL
        OR (content_key_id IS NOT NULL AND jsonb_typeof(choices) = 'string')
        OR (
            content_key_id IS NULL
            AND CASE jsonb_typeof(choices)
                WHEN 'array' THEN jsonb_array_length(choices) IN (0, 2, 3, 4)
                ELSE FALSE
            END
        )
    );

ALTER TABLE block_versions
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE block_versions
    DROP CONSTRAINT IF EXISTS block_versions_content_key_id_check;

ALTER TABLE block_versions
    ADD CONSTRAINT block_versions_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE block_proposals
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE block_proposals
    DROP CONSTRAINT IF EXISTS block_proposals_content_key_id_check;

ALTER TABLE block_proposals
    ADD CONSTRAINT block_proposals_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE block_remarks
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE block_remarks
    DROP CONSTRAINT IF EXISTS block_remarks_content_key_id_check;

ALTER TABLE block_remarks
    ADD CONSTRAINT block_remarks_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE decks
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE decks
    DROP CONSTRAINT IF EXISTS decks_content_key_id_check;

ALTER TABLE decks
    ADD CONSTRAINT decks_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);

ALTER TABLE decks
    DROP CONSTRAINT IF EXISTS decks_choice_check;

ALTER TABLE decks
    ADD CONSTRAINT decks_choice_check
    CHECK (
        choice IS NULL
        OR (content_key_id IS NOT NULL AND jsonb_typeof(choice) = 'string')
        OR (
            content_key_id IS NULL
            AND jsonb_typeof(choice) = 'array'
            AND jsonb_array_length(choice) BETWEEN 2 AND 5
            AND NOT jsonb_path_exists(
                choice,
                '$[*] ? (!exists(@.key) || !exists(@.label) || exists(@.cle) || exists(@.libelle) || exists(@.reprise))'
            )
        )
    );

ALTER TABLE deck_rounds
    ADD COLUMN IF NOT EXISTS content_key_id TEXT;

ALTER TABLE deck_rounds
    DROP CONSTRAINT IF EXISTS deck_rounds_content_key_id_check;

ALTER TABLE deck_rounds
    ADD CONSTRAINT deck_rounds_content_key_id_check
    CHECK (content_key_id IS NULL OR length(btrim(content_key_id)) BETWEEN 1 AND 64);
