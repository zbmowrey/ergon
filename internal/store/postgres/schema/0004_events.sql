-- Audit events (docs/02-domain-model.md section 12; docs/01-architecture.md 7.2 and 7.4).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- The one row that numbers events (AR-08). A unit of work takes it, by incrementing it, as its
-- last write and holds it until the commit, so units commit in seq order and seq has no gaps.
CREATE TABLE event_counter (
    one boolean PRIMARY KEY DEFAULT true CHECK (one),
    seq bigint NOT NULL CHECK (seq >= 0)
);

INSERT INTO event_counter (one, seq) VALUES (true, 0);

CREATE TABLE events (
    seq bigint PRIMARY KEY CHECK (seq > 0),
    id uuid NOT NULL UNIQUE,
    occurred_at timestamptz NOT NULL,
    actor_id uuid NOT NULL,
    on_behalf_of uuid,
    session_ref text CHECK (char_length(session_ref) <= 200),
    worker_label text CHECK (char_length(worker_label) <= 200),
    surface text NOT NULL CHECK (surface IN ('api', 'mcp', 'ui', 'system')),
    action text NOT NULL CHECK (char_length(action) BETWEEN 1 AND 100),
    entity text NOT NULL CHECK (entity IN (
        'task', 'comment', 'attachment', 'link', 'attempt', 'question', 'actor', 'lane', 'tag',
        'setting', 'view', 'credential'
    )),
    entity_id uuid NOT NULL,
    task_id uuid REFERENCES tasks (id),
    attempt_id uuid,
    changes jsonb NOT NULL CHECK (jsonb_typeof(changes) = 'array'),
    reason text CHECK (octet_length(reason) <= 65536),
    from_status text CHECK (from_status IN ('inbox', 'ready', 'claimed', 'in_progress', 'needs_owner', 'blocked', 'in_review', 'done', 'dropped')),
    to_status text CHECK (to_status IN ('inbox', 'ready', 'claimed', 'in_progress', 'needs_owner', 'blocked', 'in_review', 'done', 'dropped')),
    task_version bigint CHECK (task_version >= 1),
    request_id text CHECK (char_length(request_id) <= 200),
    idempotency_key text CHECK (char_length(idempotency_key) BETWEEN 1 AND 200),
    -- A status change names its target; only the event that files a task has no source.
    CHECK (from_status IS NULL OR to_status IS NOT NULL),
    -- An event about a task carries the task's version after it, and only such an event does.
    CHECK ((task_id IS NULL) = (task_version IS NULL))
);

-- One task's history is one lookup; one call's events are found by its request id.
CREATE INDEX events_task ON events (task_id, seq) WHERE task_id IS NOT NULL;
CREATE INDEX events_request ON events (request_id) WHERE request_id IS NOT NULL;

-- I-2 and E-3: an event is never changed or removed, whatever the code above the database
-- does. Redaction (E-7, S-06) is the one exception and brings its own file.
CREATE FUNCTION events_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'events are append-only: % refused (rule E-3)', tg_op
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TRIGGER events_append_only BEFORE UPDATE OR DELETE ON events
FOR EACH ROW EXECUTE FUNCTION events_append_only();

CREATE TRIGGER events_no_truncate BEFORE TRUNCATE ON events
FOR EACH STATEMENT EXECUTE FUNCTION events_append_only();
