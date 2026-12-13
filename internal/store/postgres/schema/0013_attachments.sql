-- Attachments (docs/02-domain-model.md section 9): here the references, the kinds that point at
-- something outside Ergon and are never fetched (P-12). The columns of a file (bytes, checksum,
-- size) and of removal come with attachment.upload and attachment.remove. Enums are text with a
-- check (AR-13); the limits of 02#18 are checked here as well as in the core.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE attachments (
    id uuid PRIMARY KEY,
    task_id uuid NOT NULL REFERENCES tasks (id),
    kind text NOT NULL CHECK (kind IN ('file', 'link', 'path', 'commit', 'pull_request', 'knowledge')),
    role text NOT NULL CHECK (role IN ('context', 'evidence', 'other')),
    title text CHECK (char_length(title) <= 200),
    description text CHECK (octet_length(description) <= 65536),
    url text CHECK (char_length(url) <= 500),
    repo text CHECK (char_length(repo) <= 500),
    path text CHECK (char_length(path) <= 500),
    ref text CHECK (char_length(ref) <= 500),
    locator text CHECK (char_length(locator) <= 500),
    external_system text CHECK (char_length(external_system) <= 500),
    external_id text CHECK (char_length(external_id) <= 500),
    added_by uuid NOT NULL REFERENCES actors (id),
    created_at timestamptz NOT NULL
);

CREATE INDEX attachments_task ON attachments (task_id, created_at, id);
