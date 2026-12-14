-- Files (docs/02-domain-model.md section 9, P-11): the columns of a file and of removal on the
-- attachments of 0013; the bytes come in 0017. AT-2 (one file per checksum on a task) is the
-- core's, decided under the task's row lock (W3-05c).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

ALTER TABLE attachments ADD COLUMN file_name text CHECK (char_length(file_name) <= 255);
ALTER TABLE attachments ADD COLUMN media_type text CHECK (char_length(media_type) <= 255);
ALTER TABLE attachments ADD COLUMN size_bytes bigint CHECK (size_bytes >= 0 AND size_bytes <= 25000000);
ALTER TABLE attachments ADD COLUMN sha256 text CHECK (sha256 ~ '^[0-9a-f]{64}$');
ALTER TABLE attachments ADD COLUMN removed_at timestamptz;
-- No foreign key: adding one scans and locks both tables, and an actor is never deleted (02#3).
ALTER TABLE attachments ADD COLUMN removed_by uuid;
