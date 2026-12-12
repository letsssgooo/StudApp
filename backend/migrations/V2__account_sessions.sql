ALTER TABLE users
    ADD COLUMN email TEXT UNIQUE,
    ADD COLUMN password_hash TEXT,
    ADD CONSTRAINT users_credentials_together CHECK ((email IS NULL) = (password_hash IS NULL)),
    ADD CONSTRAINT users_email_normalized CHECK (email <> '' AND email = lower(btrim(email)));

CREATE TABLE account_sessions (
    token_hash BYTEA PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    institution_id BIGINT
);

CREATE INDEX account_sessions_expires_at_idx ON account_sessions (expires_at);
