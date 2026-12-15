-- name: InsertAttachment :exec
INSERT INTO attachments (
id, task_id, kind, role, title, description, url, repo, path, ref, locator,
external_system, external_id, added_by, created_at, file_name, media_type, size_bytes, sha256
) VALUES (
$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
$12, $13, $14, $15, $16, $17, $18, $19
);

-- name: GetAttachment :one
SELECT * FROM attachments WHERE id = $1;

-- name: UpdateAttachment :execrows
-- What changes on an attachment: role, title, description and removal (02#9).
UPDATE attachments SET role = $2, title = $3, description = $4, removed_at = $5, removed_by = $6
WHERE id = $1;

-- name: ListTaskAttachments :many
-- One task's attachments, oldest first.
SELECT * FROM attachments WHERE task_id = $1 ORDER BY created_at, id;

-- name: PageTaskAttachments :many
-- A page of one task's attachments, oldest first: of the kind and role when set, removed ones only
-- when asked, after the position (created_at, id) when it is set.
SELECT * FROM attachments
WHERE task_id = sqlc.arg(task_id)
AND (sqlc.narg(kind)::text IS NULL OR kind = sqlc.narg(kind)::text)
AND (sqlc.narg(role)::text IS NULL OR role = sqlc.narg(role)::text)
AND (sqlc.arg(with_removed)::boolean OR removed_at IS NULL)
AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: GetTaskFile :one
-- The task's file with a checksum (AT-2).
SELECT * FROM attachments WHERE task_id = $1 AND kind = 'file' AND sha256 = $2;

-- name: FileBytes :one
-- Every stored file's bytes, removed ones included: their chunks stay (attachments.max_total_bytes).
-- A redacted file's chunks are gone.
SELECT coalesce(sum(size_bytes), 0)::bigint AS total FROM attachments WHERE kind = 'file' AND redacted_at IS NULL;

-- name: InsertAttachmentChunk :exec
INSERT INTO attachment_chunks (attachment_id, n, data) VALUES ($1, $2, $3);

-- name: GetAttachmentChunk :one
SELECT data FROM attachment_chunks WHERE attachment_id = $1 AND n = $2;

-- name: RedactAttachment :execrows
-- E-7: an attachment's text fields as redacted, and when its bytes were destroyed.
UPDATE attachments SET title = $2, description = $3, url = $4, repo = $5, path = $6, ref = $7,
locator = $8, external_system = $9, external_id = $10, file_name = $11, redacted_at = $12
WHERE id = $1;

-- name: DeleteAttachmentChunks :exec
-- E-7: a redacted file's bytes (01#8).
DELETE FROM attachment_chunks WHERE attachment_id = $1;
