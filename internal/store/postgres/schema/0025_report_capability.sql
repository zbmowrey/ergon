-- The capability report and the event entity run (docs/02-domain-model.md section 22, ERG-1637).
-- Three checks take one more word each; every stored row passes the wider check, so the binary of
-- the release before runs on this schema unchanged.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- The next statement puts the wider check in its place, in this transaction.
-- squawk-ignore ban-drop-constraint
ALTER TABLE actors DROP CONSTRAINT actors_capabilities_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE actors ADD CONSTRAINT actors_capabilities_check CHECK (
    capabilities <@ ARRAY['read', 'produce', 'consume', 'dispatch', 'relay', 'admin', 'report']::text []
);

-- The next statement puts the wider check in its place, in this transaction.
-- squawk-ignore ban-drop-constraint
ALTER TABLE credentials DROP CONSTRAINT credentials_scopes_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE credentials ADD CONSTRAINT credentials_scopes_check CHECK (
    cardinality(scopes) >= 1
    AND scopes <@ ARRAY['read', 'produce', 'consume', 'dispatch', 'relay', 'admin', 'report']::text []
);

-- The next statement puts the wider check in its place, in this transaction.
-- squawk-ignore ban-drop-constraint
ALTER TABLE events DROP CONSTRAINT events_entity_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE events ADD CONSTRAINT events_entity_check CHECK (entity IN (
    'task', 'comment', 'attachment', 'link', 'attempt', 'question', 'actor', 'lane', 'tag',
    'setting', 'view', 'credential', 'run'
));

-- The owner holds every capability (A-5). No other actor and no credential gains it here.
UPDATE actors SET capabilities = array_append(capabilities, 'report')
WHERE is_owner AND NOT 'report' = ANY(capabilities);
