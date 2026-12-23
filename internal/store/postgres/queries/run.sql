-- name: GetRun :one
SELECT * FROM scheduled_runs WHERE id = $1;

-- name: FindRun :one
SELECT * FROM scheduled_runs WHERE reporter = $1 AND source = $2 AND run_id = $3;

-- name: PutRun :exec
-- Who reported a run, which run it is, its job and its start never change once written, and a run
-- that has ended is never written again (RU-4), whatever the code above the store does.
INSERT INTO scheduled_runs (
id, reporter, source, run_id, seq, job, title, model, state, started_at, ended_at, observed_at, outcome,
first_reported_at, last_reported_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
ON CONFLICT (id) DO UPDATE SET
seq = excluded.seq, title = excluded.title, model = excluded.model, state = excluded.state,
ended_at = excluded.ended_at, observed_at = excluded.observed_at, outcome = excluded.outcome,
last_reported_at = excluded.last_reported_at
WHERE scheduled_runs.ended_at IS NULL AND scheduled_runs.seq < excluded.seq;

-- name: RedactRun :execrows
-- E-7: the run's texts, the one change a run that has ended takes. Its order, state and times stay.
UPDATE scheduled_runs SET job = $2, title = $3, model = $4, outcome = $5 WHERE id = $1;

-- name: LockRuns :exec
-- Run reports take this lock for their transaction, so the first report of a run, which has no row
-- to lock yet, is decided alone. The key is a constant of its own.
SELECT pg_advisory_xact_lock(7210469011);

-- name: ListRuns :many
-- A page of runs, newest start first: of the source, the states (comma separated) and the end times
-- asked for (each unused when null), after the position (started_at, id) when it is set.
SELECT * FROM scheduled_runs
WHERE (sqlc.narg(source)::text IS NULL OR source = sqlc.narg(source)::text)
AND (sqlc.narg(states)::text IS NULL OR state = ANY(string_to_array(sqlc.narg(states)::text, ',')))
AND (sqlc.narg(ended_from)::timestamptz IS NULL OR ended_at >= sqlc.narg(ended_from)::timestamptz)
AND (sqlc.narg(ended_before)::timestamptz IS NULL OR ended_at < sqlc.narg(ended_before)::timestamptz)
AND (sqlc.narg(after_at)::timestamptz IS NULL OR (started_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY started_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: LastRunReport :one
-- The newest report of the source, or of any source when it is null.
SELECT last_reported_at FROM scheduled_runs
WHERE sqlc.narg(source)::text IS NULL OR source = sqlc.narg(source)::text
ORDER BY last_reported_at DESC LIMIT 1;
