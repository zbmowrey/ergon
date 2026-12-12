-- name: InsertProbe :exec
INSERT INTO probes (id, label, tags, payload, bytes, created_at, seen_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetProbe :one
SELECT id, label, tags, payload, bytes, created_at, seen_at
FROM probes
WHERE id = $1;

-- name: CountProbes :one
SELECT count(*) FROM probes;
