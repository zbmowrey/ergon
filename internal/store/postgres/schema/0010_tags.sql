-- Tags (docs/02-domain-model.md section 6): created the first time a task uses one. A tag's name
-- is what a task holds; its id is what events point at.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE tags (
    id uuid PRIMARY KEY,
    name text NOT NULL UNIQUE CHECK (char_length(name) BETWEEN 1 AND 50 AND name = lower(name)),
    description text CHECK (char_length(description) <= 500),
    color text CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    created_at timestamptz NOT NULL
);
