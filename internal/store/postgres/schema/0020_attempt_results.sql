-- An attempt's result fields (docs/02-domain-model.md section 10.2): written once by
-- attempt.finish (C-09) and never edited after (R-3). The lists are JSON: null was not reported,
-- [] says none (08#7.2). Usage (10.3) comes with attempt.record_usage (W4-11).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

ALTER TABLE attempts ADD COLUMN summary text CHECK (octet_length(summary) <= 65536);
ALTER TABLE attempts ADD COLUMN changed jsonb CHECK (jsonb_typeof(changed) = 'array');
ALTER TABLE attempts ADD COLUMN commits jsonb CHECK (jsonb_typeof(commits) = 'array');
ALTER TABLE attempts ADD COLUMN verified text CHECK (octet_length(verified) <= 65536);
ALTER TABLE attempts ADD COLUMN findings jsonb CHECK (jsonb_typeof(findings) = 'array');
ALTER TABLE attempts ADD COLUMN next text CHECK (octet_length(next) <= 65536);
ALTER TABLE attempts ADD COLUMN result_raw text CHECK (octet_length(result_raw) <= 65536);
