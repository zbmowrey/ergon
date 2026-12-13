-- name: GetTag :one
SELECT * FROM tags WHERE name = $1;

-- name: ListTags :many
-- A page of tags by name, after a name, each with the number of tasks that hold it.
SELECT
sqlc.embed(tags),
(SELECT count(*) FROM task_tags WHERE task_tags.tag = tags.name)::bigint AS uses
FROM tags
WHERE name > sqlc.arg(after)::text
ORDER BY name
LIMIT sqlc.arg(max_rows);

-- name: PutTag :exec
-- The name is never changed once written.
INSERT INTO tags (id, name, description, color, created_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET description = excluded.description, color = excluded.color;

-- name: AddTag :exec
-- A tag is created the first time a task uses it (02#6); a name already there is left alone.
INSERT INTO tags (id, name, created_at) VALUES ($1, $2, $3)
ON CONFLICT (name) DO NOTHING;
