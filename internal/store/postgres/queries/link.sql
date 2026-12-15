-- name: InsertLink :exec
INSERT INTO links (id, from_task_id, to_task_id, kind, note, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetLink :one
SELECT * FROM links WHERE id = $1;

-- name: FindLink :one
SELECT * FROM links WHERE from_task_id = $1 AND to_task_id = $2 AND kind = $3;

-- name: DeleteLink :exec
DELETE FROM links WHERE id = $1;

-- name: ListTaskLinks :many
-- One task's links from either end, oldest first.
SELECT * FROM links WHERE from_task_id = $1 OR to_task_id = $1 ORDER BY created_at, id;

-- name: ListDependsOn :many
-- The depends_on links out of one task.
SELECT * FROM links WHERE from_task_id = $1 AND kind = 'depends_on' ORDER BY to_task_id;

-- name: ListDependsOnOf :many
-- The depends_on links out of any of the tasks, a comma separated list (W6-04: one read a page).
SELECT * FROM links
WHERE from_task_id = ANY(string_to_array(sqlc.arg(tasks)::text, ',')::uuid[]) AND kind = 'depends_on'
ORDER BY from_task_id, to_task_id;

-- name: LockGraph :exec
-- 01#7.3: graph edits take one advisory lock for the instance before they check for a cycle.
SELECT pg_advisory_xact_lock(7210469002);
