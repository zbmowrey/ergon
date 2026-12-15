-- A file's bytes (docs/01-architecture.md section 8, AR-09): rows of small chunks, streamed. A
-- chunk names its attachment by id with no foreign key: the attachment row is written after its
-- chunks, in the same transaction, so an upload is whole or absent (OP-3). The blob's key is the
-- attachment's id, so the model's storage_key needs no column of its own (W3-05a).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE attachment_chunks (
    attachment_id uuid NOT NULL,
    n bigint NOT NULL CHECK (n >= 0),
    data bytea NOT NULL,
    PRIMARY KEY (attachment_id, n)
);

-- Out of line and uncompressed (01#8): most files are already compressed, and reading a range of
-- chunks stays cheap.
ALTER TABLE attachment_chunks ALTER COLUMN data SET STORAGE EXTERNAL;
