-- The attempt a comment was written in (docs/02-domain-model.md section 8): comment.list filters by
-- it. Nullable: a comment written outside an attempt has none, and so has every comment stored
-- before this file. The rows are few thousand and all null, so the key's check is a moment.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE comments ADD COLUMN attempt_id uuid REFERENCES attempts (id);
