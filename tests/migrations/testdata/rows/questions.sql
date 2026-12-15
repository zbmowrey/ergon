-- A made-up question for TS-11: open, so it has no answer and no revision (questions_check1).
INSERT INTO questions (id, number, task_id, asked_by, body, options, blocking, state, answer_revision, created_at)
VALUES (
    gen_random_uuid(), 1, (SELECT id FROM tasks ORDER BY number LIMIT 1), '00000000-0000-4000-8000-000000000002',
    'x', 'null', true, 'open', 0, now()
);
