-- name: NextTaskNumber :one
SELECT nextval('task_number')::bigint;

-- name: LastOrdinal :one
SELECT coalesce(max(ordinal), '')::text FROM tasks WHERE priority = $1;

-- name: OrdinalAbove :one
-- OR-2: the least ordinal above one in a band, but for the task that moves.
SELECT coalesce(min(ordinal), '')::text FROM tasks
WHERE priority = sqlc.arg(priority) AND ordinal > sqlc.arg(of)::text COLLATE "C" AND id <> sqlc.arg(mover)::uuid;

-- name: OrdinalBelow :one
-- OR-2: the greatest ordinal below one in a band (of '': in the band), but for the task that moves.
SELECT coalesce(max(ordinal), '')::text FROM tasks
WHERE priority = sqlc.arg(priority) AND (sqlc.arg(of)::text = '' OR ordinal < sqlc.arg(of)::text COLLATE "C")
AND id <> sqlc.arg(mover)::uuid;

-- name: LockOrder :exec
-- OR-1 to OR-3: writes that give a task an ordinal take this lock for their transaction, so two
-- of them never read the same neighbours and pick one place. So do writes that give a task a new
-- external_ref (01#7.3). The key is a constant of its own.
SELECT pg_advisory_xact_lock(7210469003);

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

-- name: UpdateTask :exec
-- Writes every column of the row but its id, in the order of InsertTask, so one row type fills both.
-- number, created_by and created_at are written back unchanged: no operation changes them.
UPDATE tasks SET
number = $2, title = $3, description = $4, type = $5, external_ref = $6, created_by = $7,
source_kind = $8, source_ref = $9, source_url = $10, owner_words = $11, project = $12, repo = $13,
area = $14, status = $15, status_reason = $16, status_note = $17, blocked_on = $18, resume_status = $19,
resolution = $20, priority = $21, ordinal = $22, version = $23, effort = $24, impact = $25,
confidence = $26, risk = $27, reversible = $28, expected_minutes = $29, lane = $30, reasoning_effort = $31,
agent_kind = $32, requires_approval = $33, approved_at = $34, approved_by = $35, review_required = $36, goal = $37,
scope = $38, allowed_changes = $39, verification = $40, prohibited = $41, data_handling = $42, known_context = $43,
deliverable = $44, escalation = $45, parent_id = $46, current_attempt_id = $47, attempt_count = $48, result_attempt_id = $49,
last_event_seq = $50, created_at = $51, updated_at = $52, last_activity_at = $53, status_changed_at = $54, first_ready_at = $55,
ready_at = $56, first_claimed_at = $57, first_started_at = $58, closed_at = $59, due_at = $60, not_before = $61,
deleted_at = $62, custom = $63
WHERE id = $1;

-- name: LockTask :one
-- Takes the task's row lock until the transaction ends, so two writers of one task go one at a time.
-- NO KEY: the foreign keys of other rows to this one (a child, a link) are still checked at once, so
-- a write to a child, which holds event_counter by then, never waits for a write to its parent.
SELECT id FROM tasks WHERE id = $1 FOR NO KEY UPDATE;

-- name: LockParent :exec
-- The key share that the foreign key to the parent takes when last_event_seq is set, taken before
-- event_counter: it waits for a pull of the parent and for a change of its external_ref.
SELECT id FROM tasks WHERE id = (SELECT c.parent_id FROM tasks c WHERE c.id = $1) FOR KEY SHARE;

-- name: LockTaskKey :exec
-- external_ref is unique, so changing it needs the full row lock; it is taken at once and not grown into.
SELECT id FROM tasks WHERE id = $1 FOR UPDATE;

-- name: ShareTaskKey :exec
-- What filing a child takes on the parent before it reads it: a pull holds FOR UPDATE and skips a
-- task that is shared, so the child sees the claim or the pull, looking again, the child (PC-3).
SELECT id FROM tasks WHERE id = $1 FOR KEY SHARE;

-- name: DeleteTaskTags :exec
DELETE FROM task_tags WHERE task_id = $1;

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

-- name: NearestTaskNumbers :many
-- The numbers of live tasks nearest to a number, nearest first (a tie: the lower first). Each side
-- reads the number index from the target outwards.
SELECT near.number FROM (
(SELECT lo.number FROM tasks lo WHERE lo.deleted_at IS NULL AND lo.number <= sqlc.arg(target)::bigint ORDER BY lo.number DESC LIMIT sqlc.arg(row_limit))
UNION ALL
(SELECT hi.number FROM tasks hi WHERE hi.deleted_at IS NULL AND hi.number > sqlc.arg(target)::bigint ORDER BY hi.number LIMIT sqlc.arg(row_limit))
) near
ORDER BY abs(near.number - sqlc.arg(target)::bigint), near.number
LIMIT sqlc.arg(row_limit);

-- name: TaskIDByExternalRef :one
SELECT id FROM tasks WHERE external_ref = $1;

-- name: CountTasks :one
SELECT count(*)::bigint FROM tasks WHERE deleted_at IS NULL;

-- name: CountTasksByStatus :many
SELECT status, count(*)::bigint AS tasks FROM tasks WHERE deleted_at IS NULL GROUP BY status;
