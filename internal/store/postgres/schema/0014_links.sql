-- Links between tasks (docs/02-domain-model.md section 7; 01#7.1): one row per (from, to, kind);
-- related_to has no direction and is kept with the smaller id first, so the pair is one row.
-- Indexed from both ends. Removing a link deletes the row; its event keeps what it was (LK-4).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE links (
    id uuid PRIMARY KEY,
    from_task_id uuid NOT NULL REFERENCES tasks (id),
    to_task_id uuid NOT NULL REFERENCES tasks (id),
    kind text NOT NULL CHECK (kind IN ('depends_on', 'duplicate_of', 'supersedes', 'follow_up_of', 'related_to')),
    note text CHECK (char_length(note) <= 500),
    created_by uuid NOT NULL REFERENCES actors (id),
    created_at timestamptz NOT NULL,
    CONSTRAINT links_not_self CHECK (from_task_id <> to_task_id),
    CONSTRAINT links_related_once CHECK (kind <> 'related_to' OR from_task_id < to_task_id),
    CONSTRAINT links_once UNIQUE (from_task_id, to_task_id, kind)
);

CREATE INDEX links_to ON links (to_task_id, kind);
