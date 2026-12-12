-- The walking skeleton's probe table (docs/11-roadmap.md section 4.2). One column of each type
-- Ergon will use (01#13 B6). Implements no story; the first task of phase 2 drops it (E2.7).
CREATE TABLE probes (
    id uuid PRIMARY KEY,
    label text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 200),
    tags text[] NOT NULL,
    payload jsonb NOT NULL,
    bytes bytea NOT NULL,
    created_at timestamptz NOT NULL,
    seen_at timestamptz
);
