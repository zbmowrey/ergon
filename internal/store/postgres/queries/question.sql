-- name: NextQuestionNumber :one
SELECT nextval('question_number')::bigint;

-- name: InsertQuestion :exec
INSERT INTO questions (
id, number, task_id, attempt_id, asked_by, body, options, recommendation, blocking, state, answer,
chosen_option, answered_by, answered_on_behalf_of, answered_at, answer_revision, withdrawn_note,
created_at, closed_at, risky
) VALUES (
$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
$12, $13, $14, $15, $16, $17,
$18, $19, $20
);

-- name: UpdateQuestion :exec
-- Writes what an answer, a revision or a withdrawal changes; what was asked, by whom and on which
-- task stays as the ask wrote it.
UPDATE questions SET
state = $2, answer = $3, chosen_option = $4, answered_by = $5, answered_on_behalf_of = $6,
answered_at = $7, answer_revision = $8, withdrawn_note = $9, closed_at = $10
WHERE id = $1;

-- name: GetQuestion :one
SELECT * FROM questions WHERE id = $1;

-- name: QuestionIDByNumber :one
SELECT id FROM questions WHERE number = $1;

-- name: ListTaskQuestions :many
SELECT * FROM questions WHERE task_id = $1 ORDER BY number;

-- name: ListQuestions :many
-- question.list: the questions of the states named (comma separated), of the tasks named or every
-- task, blocking or not or either, after a number, oldest first.
SELECT * FROM questions
WHERE state = ANY(string_to_array(sqlc.arg(states)::text, ','))
AND (sqlc.narg(tasks)::text IS NULL OR task_id::text = ANY(string_to_array(sqlc.narg(tasks)::text, ',')))
AND (sqlc.narg(blocking)::boolean IS NULL OR blocking = sqlc.narg(blocking)::boolean)
AND number > sqlc.arg(after_number)::bigint
ORDER BY number
LIMIT sqlc.arg(row_limit);
