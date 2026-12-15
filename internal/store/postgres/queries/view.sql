-- name: ListViews :many
-- By name byte by byte, as the memory store compares.
SELECT * FROM views ORDER BY position, name COLLATE "C", id;

-- name: PutView :exec
-- Whether a view is built in, and when it was made, never change once written.
INSERT INTO views (id, slug, name, kind, query, is_default, position, builtin, hidden, created_at, updated_at, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (id) DO UPDATE SET
slug = excluded.slug, name = excluded.name, kind = excluded.kind, query = excluded.query,
is_default = excluded.is_default, position = excluded.position, hidden = excluded.hidden,
updated_at = excluded.updated_at, version = excluded.version;

-- name: DeleteView :exec
-- A built-in view is hidden, never deleted (SV-4).
DELETE FROM views WHERE id = $1 AND NOT builtin;

-- name: LockViews :exec
-- View writes take this lock for their transaction, so one name and one default, which span
-- views, are decided on views no other write is changing. The key is a constant of its own.
SELECT pg_advisory_xact_lock(7210469010);
