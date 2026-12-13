-- Actors (docs/02-domain-model.md section 3): every identity that calls Ergon, never deleted,
-- since events point at them. Capabilities are a text[] of the enum (AR-13 keeps enums as text
-- with a check). The hold fields come with actor.hold (C-18).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE actors (
    id uuid PRIMARY KEY,
    handle text NOT NULL UNIQUE CHECK (handle ~ '^[a-z0-9][a-z0-9-]{0,49}$'),
    display_name text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 200),
    kind text NOT NULL CHECK (kind IN ('human', 'agent', 'system')),
    agent_kind text CHECK (agent_kind ~ '^[a-z0-9][a-z0-9-]{0,49}$'),
    capabilities text [] NOT NULL CHECK (
        capabilities <@ ARRAY['read', 'produce', 'consume', 'dispatch', 'relay', 'admin']::text []
    ),
    is_owner boolean NOT NULL,
    created_at timestamptz NOT NULL,
    disabled_at timestamptz,
    last_seen_at timestamptz,
    -- An agent names what runs it; nothing else does (02#3).
    CHECK ((kind = 'agent') = (agent_kind IS NOT NULL)),
    -- The owner is a human (A-5).
    CHECK (NOT is_owner OR kind = 'human')
);

-- D-10: exactly one owner in v1. The first migration writes it, and nothing writes another.
CREATE UNIQUE INDEX actors_one_owner ON actors (is_owner) WHERE is_owner;

-- The built-in actors (decision W2-13a), with the ids of domain.SystemActorID and
-- domain.OwnerActorID: system, for what Ergon does by itself (A-4), and the owner, with every
-- capability (A-5).
INSERT INTO actors (id, handle, display_name, kind, capabilities, is_owner, created_at) VALUES
('00000000-0000-4000-8000-000000000001', 'system', 'Ergon', 'system', '{read}', false, now()),
(
    '00000000-0000-4000-8000-000000000002', 'owner', 'Owner', 'human',
    '{read,produce,consume,dispatch,relay,admin}', true, now()
);
