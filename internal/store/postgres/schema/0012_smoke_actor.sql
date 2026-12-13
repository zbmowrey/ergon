-- The smoke actor (decision P2-h): for one release the skeleton's environment token is accepted
-- beside credentials and speaks as this agent, which only reads; W2-20 removes the token. The id
-- is domain.SmokeActorID.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

INSERT INTO actors (id, handle, display_name, kind, agent_kind, capabilities, is_owner, created_at) VALUES
('00000000-0000-4000-8000-000000000003', 'smoke', 'Deploy smoke', 'agent', 'ergon-smoke', '{read}', false, now());
