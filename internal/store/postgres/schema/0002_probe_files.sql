-- The probe's streamed file (docs/11-roadmap.md section 4.2; risk check B3 in 01#13), stored as
-- 01#8 chooses for attachment bytes: rows of small chunks, streamed. Implements no story; the
-- first task of phase 2 drops both tables with the probe (E2.7).
CREATE TABLE probe_files (
    id uuid PRIMARY KEY,
    probe_id uuid NOT NULL REFERENCES probes (id),
    size bigint NOT NULL CHECK (size >= 0),
    sha256 bytea NOT NULL CHECK (octet_length(sha256) = 32),
    media_type text NOT NULL,
    created_at timestamptz NOT NULL
);

-- One blob is the chunks with its id, in order of n. The file row is written after its chunks
-- in the same transaction (01#8), so a chunk has no foreign key to it.
CREATE TABLE probe_chunks (
    blob_id uuid NOT NULL,
    n integer NOT NULL CHECK (n >= 0),
    data bytea NOT NULL,
    PRIMARY KEY (blob_id, n)
);

-- Out of line and uncompressed (01#8): most files are already compressed, and reading a range of
-- chunks stays cheap.
ALTER TABLE probe_chunks ALTER COLUMN data SET STORAGE EXTERNAL;
