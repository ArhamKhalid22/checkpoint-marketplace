CREATE TABLE auth_attempt_buckets (
    key_hash BYTEA PRIMARY KEY CHECK (octet_length(key_hash) = 32),
    window_start BIGINT NOT NULL,
    attempts INTEGER NOT NULL CHECK (attempts > 0),
    expires_at BIGINT NOT NULL
);
CREATE INDEX auth_attempt_buckets_by_expiry ON auth_attempt_buckets(expires_at);
