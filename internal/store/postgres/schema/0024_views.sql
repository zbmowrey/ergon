-- Saved views (docs/07-dashboard-views.md section 8): the address of a page under a name. The
-- three built-in views (SV-4) are written here and are hidden, never deleted; hidden and builtin
-- are columns beside 07#8's fields (decision W6-03a).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE TABLE views (
    id uuid PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(slug) <= 80),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    kind text NOT NULL CHECK (kind IN ('list', 'board', 'flow', 'waiting', 'workers')),
    query text NOT NULL CHECK (octet_length(query) <= 2000),
    is_default boolean NOT NULL,
    position bigint NOT NULL CHECK (position >= 0),
    builtin boolean NOT NULL,
    hidden boolean NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    version bigint NOT NULL CHECK (version >= 1),
    -- A hidden view is never the one / opens.
    CHECK (NOT (hidden AND is_default))
);

-- At most one view is the default (07#8).
CREATE UNIQUE INDEX views_one_default ON views (is_default) WHERE is_default;

-- The built-in views, with the ids and the fields of domain.BuiltinViews.
INSERT INTO views (id, slug, name, kind, query, is_default, position, builtin, hidden, created_at, updated_at, version)
VALUES
('00000000-0000-4000-8000-000000000201', 'stuck', 'Stuck', 'list', 'attention=stuck&sort=status_changed_at',
    false, 0, true, false, '2026-12-15T00:00:00Z', '2026-12-15T00:00:00Z', 1),
('00000000-0000-4000-8000-000000000202', 'active', 'Active', 'board',
    'status=claimed,in_progress,needs_owner,blocked,in_review&by=lane',
    false, 1, true, false, '2026-12-15T00:00:00Z', '2026-12-15T00:00:00Z', 1),
('00000000-0000-4000-8000-000000000203', 'all-open', 'All open', 'list', '',
    false, 2, true, false, '2026-12-15T00:00:00Z', '2026-12-15T00:00:00Z', 1);
