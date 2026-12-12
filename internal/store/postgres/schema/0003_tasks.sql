-- Tasks (docs/02-domain-model.md section 4; docs/01-architecture.md 7.2). One column per field
-- of the core's field table, with two exceptions: the key is not stored (it is the prefix
-- setting and the number) and the tags are rows of task_tags. Enums are text with a check
-- (AR-13). The limits of 02#18 are checked here as well as in the core: characters for a line,
-- bytes for markdown.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE SEQUENCE task_number AS bigint;

CREATE TABLE tasks (
    id uuid PRIMARY KEY,
    number bigint NOT NULL UNIQUE CHECK (number > 0),
    title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    description text CHECK (octet_length(description) <= 65536),
    type text NOT NULL CHECK (type IN ('task', 'bug', 'research', 'chore', 'decision', 'group')),
    external_ref text UNIQUE CHECK (char_length(external_ref) <= 500),
    created_by uuid NOT NULL,
    source_kind text CHECK (
        source_kind IN ('conversation', 'agent_session', 'schedule', 'dashboard', 'import', 'api')
    ),
    source_ref text CHECK (char_length(source_ref) <= 500),
    source_url text CHECK (char_length(source_url) <= 500),
    owner_words text CHECK (octet_length(owner_words) <= 65536),
    project text CHECK (char_length(project) <= 500),
    repo text CHECK (char_length(repo) <= 500),
    area text CHECK (char_length(area) <= 500),
    status text NOT NULL CHECK (status IN ('inbox', 'ready', 'claimed', 'in_progress', 'needs_owner', 'blocked', 'in_review', 'done', 'dropped')),
    status_reason text CHECK (status_reason IN (
        'unreadied', 'approval_declined', 'reopened', 'released', 'lease_expired',
        'changes_requested', 'unblocked', 'answered', 'approved', 'revived', 'question', 'approval',
        'manual', 'no_response', 'attempt_blocked', 'attempt_partial', 'attempt_failed',
        'attempts_exhausted'
    )),
    status_note text CHECK (char_length(status_note) <= 500),
    blocked_on text CHECK (char_length(blocked_on) <= 500),
    resume_status text CHECK (resume_status IN ('inbox', 'ready', 'claimed', 'in_progress', 'needs_owner', 'blocked', 'in_review', 'done', 'dropped')),
    resolution text CHECK (
        resolution IN ('completed', 'wont_do', 'duplicate', 'superseded', 'obsolete')
    ),
    priority text NOT NULL CHECK (priority IN ('urgent', 'high', 'normal', 'low')),
    ordinal text COLLATE "C" NOT NULL CHECK (char_length(ordinal) BETWEEN 1 AND 500),
    version bigint NOT NULL CHECK (version >= 1),
    effort bigint CHECK (effort BETWEEN 1 AND 5),
    impact bigint CHECK (impact BETWEEN 1 AND 5),
    confidence bigint CHECK (confidence BETWEEN 1 AND 5),
    risk text CHECK (risk IN ('low', 'medium', 'high')),
    reversible boolean,
    expected_minutes bigint CHECK (expected_minutes >= 1),
    lane text CHECK (char_length(lane) <= 500),
    reasoning_effort text CHECK (reasoning_effort IN ('low', 'medium', 'high', 'xhigh', 'max')),
    agent_kind text CHECK (char_length(agent_kind) <= 500),
    requires_approval boolean NOT NULL,
    approved_at timestamptz,
    approved_by uuid,
    review_required boolean NOT NULL,
    goal text CHECK (octet_length(goal) <= 65536),
    scope text CHECK (octet_length(scope) <= 65536),
    allowed_changes text CHECK (octet_length(allowed_changes) <= 65536),
    verification text CHECK (octet_length(verification) <= 65536),
    prohibited text CHECK (octet_length(prohibited) <= 65536),
    data_handling text CHECK (octet_length(data_handling) <= 65536),
    known_context text CHECK (octet_length(known_context) <= 65536),
    deliverable text CHECK (octet_length(deliverable) <= 65536),
    escalation text CHECK (octet_length(escalation) <= 65536),
    parent_id uuid REFERENCES tasks (id),
    current_attempt_id uuid,
    attempt_count bigint NOT NULL CHECK (attempt_count >= 0),
    result_attempt_id uuid,
    last_event_seq bigint NOT NULL CHECK (last_event_seq >= 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    last_activity_at timestamptz NOT NULL,
    status_changed_at timestamptz NOT NULL,
    first_ready_at timestamptz,
    ready_at timestamptz,
    first_claimed_at timestamptz,
    first_started_at timestamptz,
    closed_at timestamptz,
    due_at timestamptz,
    not_before timestamptz,
    deleted_at timestamptz,
    custom jsonb NOT NULL CHECK (jsonb_typeof(custom) = 'object')
);

-- OR-1: a new task goes to the end of its band, so the last ordinal of a band is one lookup.
CREATE INDEX tasks_band ON tasks (priority, ordinal);

-- A task's tags, one row each (01#7.2), so adding and removing never rewrites a set. Names
-- follow the tag rule of 02#6 and are kept lower case.
CREATE TABLE task_tags (
    task_id uuid NOT NULL REFERENCES tasks (id),
    tag text NOT NULL CHECK (char_length(tag) BETWEEN 1 AND 50 AND tag = lower(tag)),
    PRIMARY KEY (task_id, tag)
);
