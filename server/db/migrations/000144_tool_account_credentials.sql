-- API keys the owner entrusts to Odea (#3296), sealed with AES-256-GCM whatever
-- ODEA_CONTENT_ENCRYPTION says. The fingerprint, the state and the date of a key stay
-- on tool_accounts. Additive, idempotent, single-transaction safe.

CREATE TABLE IF NOT EXISTS tool_account_credentials (
    tool_account_id BIGINT PRIMARY KEY REFERENCES tool_accounts (id) ON DELETE CASCADE,
    ciphertext      BYTEA  NOT NULL CHECK (octet_length(ciphertext) > 16),
    nonce           BYTEA  NOT NULL CHECK (octet_length(nonce) = 12),
    key_id          TEXT   NOT NULL CHECK (length(key_id) BETWEEN 1 AND 64)
);
