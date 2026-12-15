-- A borrowed worker's hold (C-18, actor.hold) and an attempt's usage (02#10.3, C-19,
-- attempt.record_usage). Every column is nullable: a figure not known is NULL, never 0, and a
-- worker not held has no hold. The actors table holds a handful of rows, so the table scans the
-- two constraints take are moments.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

ALTER TABLE actors ADD COLUMN held_at timestamptz;
-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE actors ADD COLUMN held_by uuid REFERENCES actors (id);
ALTER TABLE actors ADD COLUMN held_reason text CHECK (char_length(held_reason) BETWEEN 1 AND 500);
-- A hold has its time, who set it and why, or none of the three.
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE actors ADD CONSTRAINT actors_hold_whole CHECK (
    (held_at IS NULL) = (held_by IS NULL) AND (held_at IS NULL) = (held_reason IS NULL)
);

ALTER TABLE attempts ADD COLUMN input_tokens bigint CHECK (input_tokens >= 0);
ALTER TABLE attempts ADD COLUMN output_tokens bigint CHECK (output_tokens >= 0);
ALTER TABLE attempts ADD COLUMN cache_read_tokens bigint CHECK (cache_read_tokens >= 0);
ALTER TABLE attempts ADD COLUMN cache_write_tokens bigint CHECK (cache_write_tokens >= 0);
ALTER TABLE attempts ADD COLUMN cost_usd numeric CHECK (cost_usd >= 0);
ALTER TABLE attempts ADD COLUMN tool_calls bigint CHECK (tool_calls >= 0);
ALTER TABLE attempts ADD COLUMN turns bigint CHECK (turns >= 0);
ALTER TABLE attempts ADD COLUMN active_seconds bigint CHECK (active_seconds >= 0);
ALTER TABLE attempts ADD COLUMN usage_detail jsonb CHECK (jsonb_typeof(usage_detail) = 'object');
