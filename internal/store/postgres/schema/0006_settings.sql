-- Settings (docs/02-domain-model.md section 18): a row for each setting that was set; a
-- setting with no row has its default. Read inside the transaction that needs it, with no
-- cache (01#7.2).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE settings (
    key text PRIMARY KEY CHECK (char_length(key) BETWEEN 1 AND 100),
    value jsonb NOT NULL,
    updated_at timestamptz NOT NULL
);
