-- Job priority: follow-ups of what someone just did (a cover download after
-- adding an item) run before the owner's slow background work (re-check,
-- "Fetch missing covers", import lookups), which waits its turn.
ALTER TABLE platform_job ADD COLUMN priority INTEGER NOT NULL DEFAULT 0;
DROP INDEX platform_job_queue;
CREATE INDEX platform_job_queue ON platform_job(state, priority, run_after);
