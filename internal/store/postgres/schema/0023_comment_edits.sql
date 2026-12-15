-- comment.edit (docs/02-domain-model.md section 8, CM-2): a comment's edit time. The old body stays
-- in the event that records the edit.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

ALTER TABLE comments ADD COLUMN edited_at timestamptz;
