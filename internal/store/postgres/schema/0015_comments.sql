-- Comments (docs/02-domain-model.md section 8): dated notes on a task, never deleted (CM-3). A
-- correction is a new comment whose reply_to is the old one (P-10). The attempt a comment was
-- written in and edited_at come with attempts (phase 4) and comment.edit (phase 5). Enums are
-- text with a check (AR-13); the body's limit of 02#18 is checked here as well as in the core.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE comments (
    id uuid PRIMARY KEY,
    task_id uuid NOT NULL REFERENCES tasks (id),
    author uuid NOT NULL REFERENCES actors (id),
    on_behalf_of uuid REFERENCES actors (id),
    kind text NOT NULL CHECK (kind IN ('note', 'decision', 'tried', 'failed', 'worked', 'learned', 'next')),
    body text NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 65536),
    reply_to uuid REFERENCES comments (id),
    created_at timestamptz NOT NULL,
    version bigint NOT NULL CHECK (version >= 1)
);

CREATE INDEX comments_task ON comments (task_id, created_at, id);
