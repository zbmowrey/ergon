-- name: InsertComment :exec
INSERT INTO comments (id, task_id, author, on_behalf_of, kind, body, reply_to, created_at, version, attempt_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: UpdateComment :exec
UPDATE comments SET body = $2, edited_at = $3, version = $4 WHERE id = $1;

-- name: GetComment :one
SELECT * FROM comments WHERE id = $1;

-- name: LastTaskComments :many
-- One task's last comments, oldest first.
SELECT * FROM comments
WHERE id IN (
SELECT c.id FROM comments c WHERE c.task_id = sqlc.arg(task_id) ORDER BY c.created_at DESC, c.id DESC LIMIT sqlc.arg(row_limit)
)
ORDER BY created_at, id;

-- name: ListTaskComments :many
-- A page of one task's comments, oldest first: of the kinds named (comma separated; every kind
-- when null), written in the attempt, added later than since, after the position (created_at, id), each when it is set.
SELECT * FROM comments
WHERE task_id = sqlc.arg(task_id)
AND (sqlc.narg(kinds)::text IS NULL OR kind = ANY(string_to_array(sqlc.narg(kinds)::text, ',')))
AND (sqlc.narg(attempt_id)::uuid IS NULL OR attempt_id = sqlc.narg(attempt_id)::uuid)
AND (sqlc.narg(since)::timestamptz IS NULL OR created_at > sqlc.narg(since)::timestamptz)
AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: ListTaskCommentsNewest :many
-- ListTaskComments newest first: the same parameters, the position before the page's comments. A
-- query of its own, so the index gives the order either way.
SELECT * FROM comments
WHERE task_id = sqlc.arg(task_id)
AND (sqlc.narg(kinds)::text IS NULL OR kind = ANY(string_to_array(sqlc.narg(kinds)::text, ',')))
AND (sqlc.narg(attempt_id)::uuid IS NULL OR attempt_id = sqlc.narg(attempt_id)::uuid)
AND (sqlc.narg(since)::timestamptz IS NULL OR created_at > sqlc.narg(since)::timestamptz)
AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: RedactComment :execrows
-- E-7: the one change of a comment's body (CM-3 keeps the row).
UPDATE comments SET body = $2 WHERE id = $1;
