-- name: GetActor :one
SELECT * FROM actors WHERE id = $1;

-- name: GetActorByHandle :one
SELECT * FROM actors WHERE handle = $1;

-- name: ListActors :many
SELECT * FROM actors ORDER BY handle;

-- name: PutActor :exec
-- The handle and is_owner are never changed once written.
INSERT INTO actors (
id, handle, display_name, kind, agent_kind, capabilities, is_owner, created_at, disabled_at, last_seen_at,
held_at, held_by, held_reason
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (id) DO UPDATE SET
display_name = excluded.display_name, kind = excluded.kind, agent_kind = excluded.agent_kind,
capabilities = excluded.capabilities, disabled_at = excluded.disabled_at, last_seen_at = excluded.last_seen_at,
held_at = excluded.held_at, held_by = excluded.held_by, held_reason = excluded.held_reason;
