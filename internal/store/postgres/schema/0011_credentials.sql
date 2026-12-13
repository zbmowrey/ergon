-- Credentials (docs/04-api.md section 3.1): bearer tokens, each of one actor, kept by the SHA-256
-- of the secret only. Never deleted: revoking sets revoked_at. A name is unique among an actor's
-- credentials that are not revoked, so a rotation may reuse it (decision W2-14b).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE credentials (
    id uuid PRIMARY KEY,
    actor uuid NOT NULL REFERENCES actors (id),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    scopes text [] NOT NULL CHECK (
        cardinality(scopes) >= 1
        AND scopes <@ ARRAY['read', 'produce', 'consume', 'dispatch', 'relay', 'admin']::text []
    ),
    prefix text NOT NULL CHECK (char_length(prefix) = 12),
    secret_hash text NOT NULL UNIQUE CHECK (secret_hash ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL,
    created_by uuid NOT NULL REFERENCES actors (id),
    expires_at timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at timestamptz,
    revoked_by uuid REFERENCES actors (id),
    revoke_reason text CHECK (octet_length(revoke_reason) <= 65536),
    -- Who and when are set together.
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL)),
    -- No credential for the system actor (A-4; domain.SystemActorID).
    CHECK (actor <> '00000000-0000-4000-8000-000000000001')
);

CREATE UNIQUE INDEX credentials_live_name ON credentials (actor, name) WHERE revoked_at IS NULL;
CREATE INDEX credentials_newest ON credentials (created_at DESC, id DESC);
