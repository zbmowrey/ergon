-- name: TakeEventSeq :one
-- AR-08: the counter row stays locked until the commit.
UPDATE event_counter SET seq = seq + 1 WHERE one RETURNING seq;

-- name: InsertEvent :exec
INSERT INTO events (
seq, id, occurred_at, actor_id, on_behalf_of, session_ref, worker_label, surface, action,
entity, entity_id, task_id, attempt_id, changes, reason, from_status, to_status,
task_version, request_id, idempotency_key
) VALUES (
$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20
);

-- name: SetLastEventSeq :exec
UPDATE tasks SET last_event_seq = $2 WHERE id = $1;

-- name: HighWaterSeq :one
SELECT seq FROM event_counter WHERE one;

-- name: ListEvents :many
SELECT *
FROM events
WHERE
seq > sqlc.arg(after_seq)::bigint
AND seq <= sqlc.arg(through_seq)::bigint
AND (sqlc.narg(task_id)::uuid IS NULL OR task_id = sqlc.narg(task_id)::uuid)
AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
AND (sqlc.narg(entity)::text IS NULL OR entity = sqlc.narg(entity)::text)
ORDER BY seq
LIMIT sqlc.arg(max_rows)::bigint;

-- name: AllowRedaction :exec
-- E-7: lets this transaction rewrite events' changes (schema 0019); nothing else of an event.
SELECT set_config('ergon.redaction', 'on', true);

-- name: RedactEventChanges :execrows
-- E-7: in every event about the row that holds the field, its values become the marker; a null
-- value stays null.
UPDATE events SET changes = (
SELECT jsonb_agg(CASE WHEN c.item ->> 'field' = sqlc.arg(field)::text THEN jsonb_build_object(
'field', c.item -> 'field',
'before', CASE WHEN c.item -> 'before' = 'null'::jsonb THEN c.item -> 'before' ELSE sqlc.arg(marker)::jsonb END,
'after', CASE WHEN c.item -> 'after' = 'null'::jsonb THEN c.item -> 'after' ELSE sqlc.arg(marker)::jsonb END
) ELSE c.item END ORDER BY c.n)
FROM jsonb_array_elements(events.changes) WITH ORDINALITY AS c (item, n)
)
WHERE entity = sqlc.arg(entity)::text AND entity_id = sqlc.arg(entity_id)::uuid
AND changes @> jsonb_build_array(jsonb_build_object('field', sqlc.arg(field)::text));
