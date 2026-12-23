-- Scheduled runs as their schedulers report them (docs/02-domain-model.md section 22, ERG-1637).
-- A table of its own: no reference to tasks or attempts in either direction (RU-1).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE scheduled_runs (
    id uuid PRIMARY KEY,
    reporter uuid NOT NULL REFERENCES actors (id),
    source text NOT NULL CHECK (source ~ '^[a-z0-9][a-z0-9-]{0,49}$'),
    run_id text NOT NULL CHECK (run_id ~ '^[!-~]{1,200}$'),
    seq bigint NOT NULL CHECK (seq >= 1),
    job text NOT NULL CHECK (char_length(job) BETWEEN 1 AND 200),
    title text CHECK (char_length(title) BETWEEN 1 AND 200),
    model text CHECK (char_length(model) BETWEEN 1 AND 100),
    state text NOT NULL CHECK (state IN ('running', 'waiting', 'succeeded', 'failed', 'cancelled', 'lost')),
    started_at timestamptz NOT NULL,
    ended_at timestamptz CHECK (ended_at >= started_at),
    observed_at timestamptz NOT NULL,
    outcome text CHECK (char_length(outcome) BETWEEN 1 AND 500),
    first_reported_at timestamptz NOT NULL,
    last_reported_at timestamptz NOT NULL,
    -- An end has its time, and only an end has one.
    CHECK ((state IN ('running', 'waiting')) = (ended_at IS NULL)),
    -- RU-2: one run per reporter, source and run id.
    UNIQUE (reporter, source, run_id)
);

-- The list is newest start first; the age of a source's news is its last report.
CREATE INDEX scheduled_runs_started ON scheduled_runs (started_at DESC, id DESC);
CREATE INDEX scheduled_runs_reported ON scheduled_runs (source, last_reported_at DESC);
