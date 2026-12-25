-- name: ListLanes :many
SELECT * FROM lanes ORDER BY position, key COLLATE "C";

-- name: PutLane :exec
-- The key is never changed once written.
INSERT INTO lanes (id, key, name, description, accepts_from, guarded, lease_seconds, position, archived_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (id) DO UPDATE SET
name = excluded.name, description = excluded.description, accepts_from = excluded.accepts_from,
guarded = excluded.guarded, lease_seconds = excluded.lease_seconds, position = excluded.position,
archived_at = excluded.archived_at;

-- name: LockLanes :exec
-- Lane set-up writes take this lock for their transaction, so rule LN-3, which spans lanes, is
-- decided on lanes no other write is changing. The key is a constant of its own.
SELECT pg_advisory_xact_lock(7210469001);
