-- A made-up audit event for TS-11: changes must be a JSON array, which the made-up '{}' is not.
INSERT INTO events (seq, id, occurred_at, actor_id, surface, action, entity, entity_id, changes)
VALUES (1, gen_random_uuid(), now(), gen_random_uuid(), 'api', 'x', 'task', gen_random_uuid(), '[]'::jsonb);
