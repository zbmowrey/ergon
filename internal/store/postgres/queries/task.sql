-- name: NextTaskNumber :one
SELECT nextval('task_number')::bigint;

-- name: LastOrdinal :one
SELECT coalesce(max(ordinal), '')::text FROM tasks WHERE priority = $1;

-- name: InsertTask :exec
INSERT INTO tasks (
id, number, title, description, type, external_ref,
created_by, source_kind, source_ref, source_url, owner_words,
project, repo, area,
status, status_reason, status_note, blocked_on, resume_status, resolution, priority, ordinal, version,
effort, impact, confidence, risk, reversible, expected_minutes,
lane, reasoning_effort, agent_kind, requires_approval, approved_at, approved_by, review_required,
goal, scope, allowed_changes, verification, prohibited, data_handling, known_context, deliverable, escalation,
parent_id, current_attempt_id, attempt_count, result_attempt_id, last_event_seq,
created_at, updated_at, last_activity_at, status_changed_at, first_ready_at, ready_at,
first_claimed_at, first_started_at, closed_at, due_at, not_before, deleted_at,
custom
) VALUES (
$1, $2, $3, $4, $5, $6,
$7, $8, $9, $10, $11,
$12, $13, $14,
$15, $16, $17, $18, $19, $20, $21, $22, $23,
$24, $25, $26, $27, $28, $29,
$30, $31, $32, $33, $34, $35, $36,
$37, $38, $39, $40, $41, $42, $43, $44, $45,
$46, $47, $48, $49, $50,
$51, $52, $53, $54, $55, $56,
$57, $58, $59, $60, $61, $62,
$63
);

-- name: InsertTaskTag :exec
INSERT INTO task_tags (task_id, tag) VALUES ($1, $2);

-- name: GetTask :one
-- The tags come in the same statement, so the row and its tags describe one moment. A tag
-- holds no space (02#6), so a space joins them.
SELECT
sqlc.embed(tasks),
coalesce((SELECT string_agg(tag, ' ' ORDER BY tag) FROM task_tags WHERE task_id = tasks.id), '')::text AS tag_list
FROM tasks
WHERE id = $1;

-- name: TaskIDByNumber :one
SELECT id FROM tasks WHERE number = $1;

-- name: TaskIDByExternalRef :one
SELECT id FROM tasks WHERE external_ref = $1;

-- name: CountTasks :one
SELECT count(*)::bigint FROM tasks WHERE deleted_at IS NULL;
