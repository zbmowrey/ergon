-- Attempts (docs/02-domain-model.md section 10.1): one consumer's try at a task, created by a
-- claim and holding the lease while it is open. The result and usage fields (10.2, 10.3) come
-- with attempt.finish. The partial unique index is invariant I-3 in the database itself: a task
-- has at most one open attempt. The checks are I-17 (a lease exactly while claimed or running)
-- and an outcome exactly once ended. Enums are text with a check (AR-13).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE attempts (
    id uuid PRIMARY KEY,
    task_id uuid NOT NULL REFERENCES tasks (id),
    number bigint NOT NULL CHECK (number >= 1),
    state text NOT NULL CHECK (state IN ('claimed', 'running', 'waiting', 'ended')),
    outcome text CHECK (
        outcome IN ('done', 'partial', 'blocked', 'failed', 'released', 'expired', 'cancelled')
    ),
    claimed_by uuid NOT NULL REFERENCES actors (id),
    holder uuid NOT NULL REFERENCES actors (id),
    worker_label text CHECK (char_length(worker_label) <= 500),
    session_ref text CHECK (char_length(session_ref) <= 500),
    agent_kind text CHECK (char_length(agent_kind) <= 500),
    model text CHECK (char_length(model) <= 500),
    lane text NOT NULL CHECK (char_length(lane) <= 500),
    task_lane text NOT NULL CHECK (char_length(task_lane) <= 500),
    task_version_at_claim bigint NOT NULL CHECK (task_version_at_claim >= 1),
    contract_snapshot jsonb NOT NULL,
    claimed_at timestamptz NOT NULL,
    started_at timestamptz,
    lease_expires_at timestamptz,
    last_heartbeat_at timestamptz,
    heartbeat_count bigint NOT NULL CHECK (heartbeat_count >= 0),
    progress_note text CHECK (char_length(progress_note) <= 500),
    progress_at timestamptz,
    nudge_count bigint NOT NULL CHECK (nudge_count >= 0),
    last_nudge_at timestamptz,
    notified_seq bigint NOT NULL CHECK (notified_seq >= 0),
    ended_at timestamptz,
    ended_by uuid REFERENCES actors (id),
    end_note text CHECK (octet_length(end_note) <= 65536),
    stale_call_at timestamptz,
    stale_call_count bigint NOT NULL CHECK (stale_call_count >= 0),
    UNIQUE (task_id, number),
    CHECK ((state IN ('claimed', 'running')) = (lease_expires_at IS NOT NULL)),
    CHECK ((state = 'ended') = (outcome IS NOT NULL)),
    CHECK ((state = 'ended') = (ended_at IS NOT NULL))
);

CREATE UNIQUE INDEX attempts_one_open ON attempts (task_id) WHERE state <> 'ended';
CREATE INDEX attempts_lease ON attempts (lease_expires_at) WHERE state IN ('claimed', 'running');
CREATE INDEX attempts_holder ON attempts (holder) WHERE state <> 'ended';
