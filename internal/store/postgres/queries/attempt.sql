-- name: InsertAttempt :exec
INSERT INTO attempts (
id, task_id, number, state, outcome, claimed_by, holder, worker_label, session_ref, agent_kind, model,
lane, task_lane, task_version_at_claim, contract_snapshot, claimed_at, started_at, lease_expires_at,
last_heartbeat_at, heartbeat_count, progress_note, progress_at, nudge_count, last_nudge_at, notified_seq,
ended_at, ended_by, end_note, stale_call_at, stale_call_count, summary, changed, commits, verified,
findings, next, result_raw, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd,
tool_calls, turns, active_seconds, usage_detail
) VALUES (
$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
$12, $13, $14, $15, $16, $17, $18,
$19, $20, $21, $22, $23, $24, $25,
$26, $27, $28, $29, $30, $31, $32, $33, $34,
$35, $36, $37, $38, $39, $40, $41, $42,
$43, $44, $45, $46
);

-- name: UpdateAttempt :exec
-- Writes what an attempt's life changes, its result included; who claimed it, for which task and
-- lane, and what it was told stay as the claim wrote them.
UPDATE attempts SET
state = $2, outcome = $3, worker_label = $4, session_ref = $5, model = $6, started_at = $7,
lease_expires_at = $8, last_heartbeat_at = $9, heartbeat_count = $10, progress_note = $11, progress_at = $12,
nudge_count = $13, last_nudge_at = $14, notified_seq = $15, ended_at = $16, ended_by = $17, end_note = $18,
stale_call_at = $19, stale_call_count = $20, summary = $21, changed = $22, commits = $23, verified = $24,
findings = $25, next = $26, result_raw = $27, input_tokens = $28, output_tokens = $29, cache_read_tokens = $30,
cache_write_tokens = $31, cost_usd = $32, tool_calls = $33, turns = $34, active_seconds = $35, usage_detail = $36
WHERE id = $1;

-- name: GetAttempt :one
SELECT * FROM attempts WHERE id = $1;

-- name: ListTaskAttempts :many
SELECT * FROM attempts WHERE task_id = $1 ORDER BY number;

-- name: ListOpenAttempts :many
-- The attempts not ended, oldest claim first: of the lanes named (comma separated), or every one.
SELECT * FROM attempts
WHERE state <> 'ended' AND (sqlc.narg(lanes)::text IS NULL OR lane = ANY(string_to_array(sqlc.narg(lanes)::text, ',')))
ORDER BY claimed_at, id;

-- name: ListAttemptsBy :many
-- attempt.list's stored filters, each a comma separated list of any of its values or NULL for none;
-- oldest claim first. The lease state is read at the clock by the core, never stored (CL-8).
SELECT * FROM attempts
WHERE (sqlc.narg(tasks)::text IS NULL OR task_id = ANY(string_to_array(sqlc.narg(tasks)::text, ',')::uuid[]))
AND (sqlc.narg(holders)::text IS NULL OR holder = ANY(string_to_array(sqlc.narg(holders)::text, ',')::uuid[]))
AND (sqlc.narg(claimed_by)::text IS NULL OR claimed_by = ANY(string_to_array(sqlc.narg(claimed_by)::text, ',')::uuid[]))
AND (sqlc.narg(lanes)::text IS NULL OR lane = ANY(string_to_array(sqlc.narg(lanes)::text, ',')))
AND (sqlc.narg(states)::text IS NULL OR state = ANY(string_to_array(sqlc.narg(states)::text, ',')))
AND (sqlc.narg(outcomes)::text IS NULL OR outcome = ANY(string_to_array(sqlc.narg(outcomes)::text, ',')))
ORDER BY claimed_at, id;

-- name: ListExpiredAttempts :many
-- CL-8: the claimed or running attempts whose lease ran out by now, soonest expiry first (the
-- partial index on lease_expires_at).
SELECT * FROM attempts
WHERE state IN ('claimed', 'running') AND lease_expires_at <= sqlc.arg(now)::timestamptz
ORDER BY lease_expires_at, id
LIMIT sqlc.arg(row_limit);

-- name: ClaimNext :one
-- CL-1, CL-2 (01#7.3): the first eligible task of the lanes named, in the one order of 13.5,
-- locked, passing over a task another claim holds at this instant (SKIP LOCKED).
SELECT t.id FROM tasks t
WHERE t.status = 'ready' AND t.deleted_at IS NULL AND t.type <> 'group'
AND t.lane = ANY(string_to_array(sqlc.arg(lanes)::text, ','))
AND (sqlc.arg(any_kind)::boolean OR t.agent_kind IS NULL OR t.agent_kind = sqlc.narg(agent_kind)::text)
AND (t.not_before IS NULL OR t.not_before <= sqlc.arg(now)::timestamptz)
AND (NOT sqlc.arg(approved)::boolean OR NOT t.requires_approval OR t.approved_at IS NOT NULL)
AND NOT EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id)
AND NOT EXISTS (
SELECT 1 FROM links l JOIN tasks d ON d.id = l.to_task_id
WHERE l.from_task_id = t.id AND l.kind = 'depends_on' AND d.status <> 'done'
)
AND NOT EXISTS (SELECT 1 FROM lanes ln WHERE ln.key = t.lane AND ln.archived_at IS NOT NULL)
ORDER BY CASE t.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END, t.ordinal, t.number
LIMIT 1
FOR UPDATE OF t SKIP LOCKED;

-- name: HasChild :one
SELECT EXISTS (SELECT 1 FROM tasks WHERE parent_id = sqlc.arg(parent)::uuid);

-- name: EligibleTasks :many
-- queue.peek: the eligible tasks of the lanes named, in pull order, without locks.
SELECT t.id FROM tasks t
WHERE t.status = 'ready' AND t.deleted_at IS NULL AND t.type <> 'group'
AND t.lane = ANY(string_to_array(sqlc.arg(lanes)::text, ','))
AND (sqlc.arg(any_kind)::boolean OR t.agent_kind IS NULL OR t.agent_kind = sqlc.narg(agent_kind)::text)
AND (t.not_before IS NULL OR t.not_before <= sqlc.arg(now)::timestamptz)
AND (NOT sqlc.arg(approved)::boolean OR NOT t.requires_approval OR t.approved_at IS NOT NULL)
AND NOT EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id)
AND NOT EXISTS (
SELECT 1 FROM links l JOIN tasks d ON d.id = l.to_task_id
WHERE l.from_task_id = t.id AND l.kind = 'depends_on' AND d.status <> 'done'
)
AND NOT EXISTS (SELECT 1 FROM lanes ln WHERE ln.key = t.lane AND ln.archived_at IS NOT NULL)
ORDER BY CASE t.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END, t.ordinal, t.number
LIMIT sqlc.arg(row_limit);

-- name: CountEligibleTasks :one
SELECT count(*)::bigint FROM tasks t
WHERE t.status = 'ready' AND t.deleted_at IS NULL AND t.type <> 'group'
AND t.lane = ANY(string_to_array(sqlc.arg(lanes)::text, ','))
AND (sqlc.arg(any_kind)::boolean OR t.agent_kind IS NULL OR t.agent_kind = sqlc.narg(agent_kind)::text)
AND (t.not_before IS NULL OR t.not_before <= sqlc.arg(now)::timestamptz)
AND (NOT sqlc.arg(approved)::boolean OR NOT t.requires_approval OR t.approved_at IS NOT NULL)
AND NOT EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id)
AND NOT EXISTS (
SELECT 1 FROM links l JOIN tasks d ON d.id = l.to_task_id
WHERE l.from_task_id = t.id AND l.kind = 'depends_on' AND d.status <> 'done'
)
AND NOT EXISTS (SELECT 1 FROM lanes ln WHERE ln.key = t.lane AND ln.archived_at IS NOT NULL);
