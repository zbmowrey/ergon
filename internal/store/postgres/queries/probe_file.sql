-- name: InsertProbeFile :exec
INSERT INTO probe_files (id, probe_id, size, sha256, media_type, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetProbeFile :one
SELECT id, probe_id, size, sha256, media_type, created_at
FROM probe_files
WHERE id = $1;

-- name: InsertProbeChunk :exec
INSERT INTO probe_chunks (blob_id, n, data)
VALUES ($1, $2, $3);

-- name: GetProbeChunk :one
SELECT data
FROM probe_chunks
WHERE blob_id = $1 AND n = $2;
