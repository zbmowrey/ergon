-- No historical event proves which brief the owner saw. Invalidate each open
-- approval once, with writers paused. Keep leases and question waits intact.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

DO $$
DECLARE
    prior tasks%ROWTYPE;
    revised tasks%ROWTYPE;
    next_seq bigint;
    gate boolean;
BEGIN
    FOR prior IN SELECT * FROM tasks
        WHERE deleted_at IS NULL AND status NOT IN ('done', 'dropped')
          AND (approved_at IS NOT NULL OR approved_by IS NOT NULL
               OR (status = 'ready' AND requires_approval))
        ORDER BY id FOR UPDATE
    LOOP
        gate := prior.status = 'ready' AND prior.requires_approval;
        UPDATE event_counter SET seq = seq + 1 WHERE one RETURNING seq INTO STRICT next_seq;
        UPDATE tasks SET approved_at = NULL, approved_by = NULL,
            status = CASE WHEN gate THEN 'needs_owner' ELSE status END,
            status_reason = CASE WHEN gate THEN 'approval' ELSE status_reason END,
            status_note = CASE WHEN gate THEN NULL ELSE status_note END,
            resume_status = CASE WHEN gate THEN 'ready' ELSE resume_status END,
            status_changed_at = CASE WHEN gate THEN now() ELSE status_changed_at END,
            updated_at = now(), last_activity_at = now(),
            version = version + 1, last_event_seq = next_seq
        WHERE id = prior.id RETURNING * INTO STRICT revised;

        INSERT INTO events (seq, id, occurred_at, actor_id, surface, action, entity,
                            entity_id, task_id, task_version, from_status, to_status, reason, changes)
        SELECT next_seq, gen_random_uuid(), now(), '00000000-0000-4000-8000-000000000001',
               'system', 'task.update', 'task', prior.id, prior.id, revised.version,
               CASE WHEN gate THEN prior.status END, CASE WHEN gate THEN revised.status END,
               'Upgrade requires fresh approval of the current brief',
               jsonb_agg(jsonb_build_object('field', field, 'before', old_value, 'after', new_value) ORDER BY pos)
        FROM (VALUES
            (1, 'status', to_jsonb(prior.status), to_jsonb(revised.status)),
            (2, 'status_reason', to_jsonb(prior.status_reason), to_jsonb(revised.status_reason)),
            (3, 'status_note', to_jsonb(prior.status_note), to_jsonb(revised.status_note)),
            (4, 'resume_status', to_jsonb(prior.resume_status), to_jsonb(revised.resume_status)),
            (5, 'approved_at', to_jsonb(prior.approved_at), to_jsonb(revised.approved_at)),
            (6, 'approved_by', to_jsonb(prior.approved_by), to_jsonb(revised.approved_by)),
            (7, 'status_changed_at', to_jsonb(prior.status_changed_at), to_jsonb(revised.status_changed_at))
        ) AS delta(pos, field, old_value, new_value)
        WHERE old_value IS DISTINCT FROM new_value;
    END LOOP;
END $$;
