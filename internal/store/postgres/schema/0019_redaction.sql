-- Redaction (docs/02-domain-model.md E-7, story S-06): the one change an event may take. The owner
-- replaces private content with a marker in its row and in every event that held it; a file's
-- bytes are deleted. The trigger of 0004 still refuses every other update and every delete: an
-- update passes only inside a transaction that set ergon.redaction to on, and only when nothing
-- but the event's changes differs.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

ALTER TABLE attachments ADD COLUMN redacted_at timestamptz;

CREATE OR REPLACE FUNCTION events_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF tg_op = 'UPDATE' AND current_setting('ergon.redaction', true) = 'on'
        AND (to_jsonb(new) - 'changes') = (to_jsonb(old) - 'changes') THEN
        RETURN new;
    END IF;
    RAISE EXCEPTION 'events are append-only: % refused (rule E-3)', tg_op
        USING ERRCODE = 'restrict_violation';
END;
$$;
