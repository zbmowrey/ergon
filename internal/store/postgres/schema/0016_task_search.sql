-- task.search (docs/04-api.md 7.6, story P-04; docs/01-architecture.md 7.5): PostgreSQL full-text
-- search over the task's words and its comments. Expression indexes rather than generated columns
-- (decision W3-06a): the vectors are never read back, so no row or generated struct changes. The
-- store's query repeats each expression exactly (internal/store/postgres/search.go), which is
-- what lets the planner use the index. Weights: the title A, the owner's words and description B,
-- the work contract C. Questions join when they are built (phase 4).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- Each index is built without CONCURRENTLY (decision W3-06b): every store file runs in its own
-- transaction, where CONCURRENTLY cannot run, and a single-owner LAN service holds a few thousand
-- tasks, so writes wait for well under a second while the build runs, inside lock_timeout above.
-- squawk-ignore require-concurrent-index-creation
CREATE INDEX tasks_search ON tasks USING gin ((
    setweight(to_tsvector('english'::regconfig, title), 'A')
    || setweight(to_tsvector('english'::regconfig, coalesce(owner_words, '') || ' ' || coalesce(description, '')), 'B')
    || setweight(to_tsvector('english'::regconfig, coalesce(goal, '') || ' ' || coalesce(scope, '') || ' '
        || coalesce(allowed_changes, '') || ' ' || coalesce(verification, '') || ' ' || coalesce(prohibited, '') || ' '
        || coalesce(data_handling, '') || ' ' || coalesce(known_context, '') || ' ' || coalesce(deliverable, '') || ' '
        || coalesce(escalation, '')), 'C')
));

-- squawk-ignore require-concurrent-index-creation
CREATE INDEX comments_search ON comments USING gin ((to_tsvector('english'::regconfig, body)));
