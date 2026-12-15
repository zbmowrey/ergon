-- A made-up attempt for TS-11: claimed, so it holds a lease (I-17: attempts_check) and no outcome.
INSERT INTO attempts (
    id, task_id, number, state, claimed_by, holder, lane, task_lane, task_version_at_claim, contract_snapshot,
    claimed_at, lease_expires_at, heartbeat_count, nudge_count, notified_seq, stale_call_count
)
VALUES (
    gen_random_uuid(), (SELECT id FROM tasks ORDER BY number LIMIT 1), 1, 'claimed',
    '00000000-0000-4000-8000-000000000002', '00000000-0000-4000-8000-000000000002', 'any', 'any', 1, '{}',
    now(), now() + interval '30 minutes', 0, 0, 0, 0
);
