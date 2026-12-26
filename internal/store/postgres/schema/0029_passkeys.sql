-- The owner's passkeys and the challenges they answer (docs/02-domain-model.md section 11.1, decision
-- ERG-2543): with ERGON_APPROVAL_PASSKEY on, an approval and an answer to a risky question need a
-- passkey's signature made for that one request and decision. Nothing here is a secret: a passkey's row
-- holds the public key, and an enrolment's challenge is a hash of the console's one-time code. A
-- removed passkey keeps its row, and a used challenge stays: it says which passkey decided what. Unused
-- challenges are deleted once they are old.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE passkeys (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    credential_id bytea NOT NULL UNIQUE CHECK (octet_length(credential_id) BETWEEN 1 AND 1023),
    public_key bytea NOT NULL CHECK (octet_length(public_key) = 65),
    sign_count bigint NOT NULL CHECK (sign_count >= 0),
    created_at timestamptz NOT NULL,
    last_used_at timestamptz,
    removed_at timestamptz
);

CREATE TABLE passkey_challenges (
    challenge bytea PRIMARY KEY CHECK (octet_length(challenge) = 32),
    nonce bytea NOT NULL,
    op text NOT NULL CHECK (char_length(op) BETWEEN 1 AND 100),
    entity_id uuid,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    passkey_id uuid REFERENCES passkeys (id),
    CHECK ((used_at IS NULL) = (passkey_id IS NULL))
);

-- The asker's mark that a question is risky. A question asked before this file has none; one that is an
-- approval counts as risky without it.
ALTER TABLE questions ADD COLUMN risky boolean NOT NULL DEFAULT false;
