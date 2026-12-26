-- name: PutPasskey :exec
-- A passkey's key, name and time never change once written: a use moves its counter, a removal ends it.
INSERT INTO passkeys (id, name, credential_id, public_key, sign_count, created_at, last_used_at, removed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (id) DO UPDATE SET
sign_count = excluded.sign_count, last_used_at = excluded.last_used_at, removed_at = excluded.removed_at;

-- name: LockPasskeys :many
-- Every passkey, removed ones too, oldest first. Locked, so two uses of one key's counter take turns.
SELECT * FROM passkeys ORDER BY created_at, id FOR UPDATE;

-- name: InsertPasskeyChallenge :exec
INSERT INTO passkey_challenges (challenge, nonce, op, entity_id, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: LockPasskeyChallenge :one
SELECT * FROM passkey_challenges WHERE challenge = $1 FOR UPDATE;

-- name: UsePasskeyChallenge :execrows
-- Once only, whatever the code above the store does.
UPDATE passkey_challenges SET used_at = $2, passkey_id = $3 WHERE challenge = $1 AND used_at IS NULL;

-- name: DropPasskeyChallenges :exec
-- The unused ones of op that end at until or before; a used one stays, for it says what it decided.
DELETE FROM passkey_challenges WHERE used_at IS NULL AND op = $1 AND expires_at <= sqlc.arg(until)::timestamptz;
