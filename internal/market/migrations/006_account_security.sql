ALTER TABLE users
    ADD COLUMN verified_at bigint,
    ADD COLUMN google_subject text UNIQUE,
    ADD COLUMN role text NOT NULL DEFAULT 'customer'
      CHECK (role IN ('customer','seller','support','moderator','finance','admin','super_admin')),
    ADD COLUMN mfa_secret bytea,
    ADD COLUMN mfa_step bigint NOT NULL DEFAULT -1,
    ADD COLUMN credential_version bigint NOT NULL DEFAULT 0;

ALTER TABLE sessions
    ADD COLUMN device_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    ADD COLUMN started bigint NOT NULL DEFAULT extract(epoch FROM now())::bigint,
    ADD COLUMN device text NOT NULL DEFAULT 'Unknown browser',
    ADD COLUMN second_factor boolean NOT NULL DEFAULT false;
CREATE INDEX sessions_by_user ON sessions(user_id);

CREATE TABLE security_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    action text NOT NULL, device text NOT NULL, created bigint NOT NULL
);
CREATE INDEX events_by_user ON security_events(user_id, id DESC);

CREATE TABLE account_tokens (
    digest bytea PRIMARY KEY, user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK(kind IN ('verify','reset','google_mfa','enroll')),
    expires bigint NOT NULL, data bytea, UNIQUE(user_id,kind)
);
CREATE TABLE google_flows (
    state_hash bytea PRIMARY KEY, browser_hash bytea NOT NULL,
    verifier text NOT NULL, nonce text NOT NULL, expires bigint NOT NULL,
    link_session bytea REFERENCES sessions(token_hash) ON DELETE CASCADE
);
CREATE TABLE backup_codes (
    user_id text REFERENCES users(id) ON DELETE CASCADE, digest bytea NOT NULL,
    PRIMARY KEY (user_id,digest)
);
CREATE TABLE vault_config (singleton boolean PRIMARY KEY CHECK(singleton), check_value bytea NOT NULL);
ALTER TABLE inventory_keys ADD COLUMN sealed_code bytea;
CREATE TABLE mfa_vault_config (singleton boolean PRIMARY KEY CHECK(singleton), check_value bytea NOT NULL);
