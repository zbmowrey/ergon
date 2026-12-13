-- name: GetCredential :one
SELECT * FROM credentials WHERE id = $1;

-- name: GetCredentialByHash :one
SELECT * FROM credentials WHERE secret_hash = $1;

-- name: ListCredentials :many
-- Newest first; an actor's own when actor is set (04#3.1).
SELECT * FROM credentials
WHERE sqlc.narg(actor)::uuid IS NULL OR actor = sqlc.narg(actor)::uuid
ORDER BY created_at DESC, id DESC;

-- name: PutCredential :exec
-- What a credential is issued with never changes; revoking and use set the rest.
INSERT INTO credentials (
id, actor, name, scopes, prefix, secret_hash, created_at, created_by, expires_at, last_used_at,
revoked_at, revoked_by, revoke_reason
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (id) DO UPDATE SET
last_used_at = excluded.last_used_at, revoked_at = excluded.revoked_at, revoked_by = excluded.revoked_by,
revoke_reason = excluded.revoke_reason;

-- name: TouchCredential :exec
-- last_used_at moves forward only; the core asks at most once a minute (04#3.1).
UPDATE credentials SET last_used_at = $2
WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < $2);
