-- Idempotency records (docs/04-api.md section 4; docs/01-architecture.md 7.2): one per actor
-- and key (IK-3), with the call's operation and fingerprint (IK-4) and the answer to replay.
-- The worker removes records older than 24 hours (IK-7).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE idempotency_keys (
    actor_id uuid NOT NULL,
    key text NOT NULL CHECK (char_length(key) BETWEEN 1 AND 200),
    operation text NOT NULL CHECK (char_length(operation) BETWEEN 1 AND 100),
    fingerprint bytea NOT NULL CHECK (octet_length(fingerprint) = 32),
    answer jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (actor_id, key)
);

CREATE INDEX idempotency_keys_age ON idempotency_keys (created_at);
