-- Pending setups belong to one session and never change the login requirements.
CREATE TABLE operator_mfa (
    operator_id text PRIMARY KEY REFERENCES operators(id) ON DELETE CASCADE,
    secret_ciphertext text NOT NULL,
    recovery_hashes text[] NOT NULL,
    pending_session text REFERENCES operator_sessions(token_hash) ON DELETE CASCADE,
    pending_until timestamptz,
    last_step bigint,
    recovery_session text,
    recovery_until timestamptz,
    CHECK ((last_step IS NULL AND pending_session IS NOT NULL AND pending_until IS NOT NULL)
        OR (last_step IS NOT NULL AND pending_session IS NULL AND pending_until IS NULL))
);
CREATE INDEX idx_operator_mfa_pending_session ON operator_mfa(pending_session) WHERE pending_session IS NOT NULL;
