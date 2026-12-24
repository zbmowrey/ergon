-- The reads of the Today page (docs/07-dashboard-views.md 3.8, ERG-2088): the open runs, the runs
-- that ended in a day, and the last report of any source. Without these each reads every run ever
-- reported. The table holds few rows when this runs, so the builds hold up a report for a moment only.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- squawk-ignore require-concurrent-index-creation
CREATE INDEX scheduled_runs_open ON scheduled_runs (started_at DESC, id DESC) WHERE state IN ('running', 'waiting');
-- squawk-ignore require-concurrent-index-creation
CREATE INDEX scheduled_runs_ended ON scheduled_runs (ended_at);
-- squawk-ignore require-concurrent-index-creation
CREATE INDEX scheduled_runs_last_report ON scheduled_runs (last_reported_at DESC);
