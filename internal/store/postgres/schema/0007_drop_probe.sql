SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- The walking skeleton's probe goes (docs/11-roadmap.md P2-c, E2.7; decision W2-12g): its rows
-- held made-up values for the phase 1 risk checks and nothing reads them. Files are never edited
-- after a release (F8, W2-07), so 0001 and 0002 stay and this one drops what they made.
-- ban-drop-table is ignored on purpose: the clients that read these tables are the probe's own
-- routes, tools and page prop, all gone in this release; only the old pods of a rollout could
-- still ask, and they answer the probe's calls with an error for the seconds the rollout takes.
-- squawk-ignore ban-drop-table
DROP TABLE probe_files;
-- squawk-ignore ban-drop-table
DROP TABLE probe_chunks;
-- squawk-ignore ban-drop-table
DROP TABLE probes;
