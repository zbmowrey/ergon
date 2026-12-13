-- Lanes (docs/02-domain-model.md section 6): the queues tasks are routed to. A lane's key is what
-- a task holds; its id is what events point at. A lane is archived, never deleted.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE lanes (
    id uuid PRIMARY KEY,
    key text NOT NULL UNIQUE CHECK (key ~ '^[a-z0-9][a-z0-9-]{0,49}$'),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    description text CHECK (char_length(description) <= 500),
    -- LN-3 (no guarded lane in it) spans rows, so the core holds it under the lanes lock.
    accepts_from text [] NOT NULL,
    guarded boolean NOT NULL,
    lease_seconds bigint CHECK (lease_seconds >= 1),
    position bigint NOT NULL CHECK (position >= 0),
    archived_at timestamptz,
    -- The built-in lane any is never guarded or archived.
    CHECK (key <> 'any' OR (NOT guarded AND archived_at IS NULL))
);

-- The built-in lane (decision W2-13a), with the id of domain.BuiltinLane.
INSERT INTO lanes (id, key, name, accepts_from, guarded, position)
VALUES ('00000000-0000-4000-8000-000000000101', 'any', 'Any', '{}', false, 0);
