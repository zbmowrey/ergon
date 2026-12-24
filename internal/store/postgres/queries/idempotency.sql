-- name: TryLockIdempotencyKey :one
-- IK-5: the key's lock, tried and not waited for, held until the unit of work ends.
SELECT pg_try_advisory_xact_lock(hashtextextended(sqlc.arg(actor_id)::uuid::text || ' ' || sqlc.arg(key)::text, 0));

-- name: GetIdempotencyRecord :one
SELECT * FROM idempotency_keys WHERE actor_id = $1 AND key = $2;

-- name: PutIdempotencyRecord :exec
INSERT INTO idempotency_keys (actor_id, key, operation, fingerprint, answer, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (actor_id, key) DO UPDATE SET
operation = excluded.operation,
fingerprint = excluded.fingerprint,
answer = excluded.answer,
created_at = excluded.created_at;

-- name: DeleteIdempotencyRecords :execrows
-- IK-7: the oldest records created at or before through. A row another transaction holds is a key in
-- use again: skipped, not waited for.
DELETE FROM idempotency_keys WHERE (actor_id, key) IN (
SELECT k.actor_id, k.key FROM idempotency_keys AS k
WHERE k.created_at <= sqlc.arg(through)
ORDER BY k.created_at LIMIT sqlc.arg(max_rows)
FOR UPDATE SKIP LOCKED
);
