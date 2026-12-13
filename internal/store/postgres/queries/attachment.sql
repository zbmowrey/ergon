-- name: InsertAttachment :exec
INSERT INTO attachments (
id, task_id, kind, role, title, description, url, repo, path, ref, locator,
external_system, external_id, added_by, created_at
) VALUES (
$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
$12, $13, $14, $15
);

-- name: ListTaskAttachments :many
-- One task's attachments, oldest first.
SELECT * FROM attachments WHERE task_id = $1 ORDER BY created_at, id;
