-- A made-up link for TS-11: its two ends must be different tasks (LK-1, links_not_self), so a
-- second task is copied from the made-up one with a new id and number.
INSERT INTO tasks
SELECT (jsonb_populate_record(t, jsonb_build_object('id', gen_random_uuid(), 'number', t.number + 1))).*
FROM tasks AS t ORDER BY t.number DESC LIMIT 1;
INSERT INTO links (id, from_task_id, to_task_id, kind, note, created_by, created_at)
VALUES (
    gen_random_uuid(), (SELECT id FROM tasks ORDER BY number LIMIT 1), (SELECT id FROM tasks ORDER BY number DESC LIMIT 1),
    'depends_on', NULL, (SELECT id FROM actors LIMIT 1), now()
);
