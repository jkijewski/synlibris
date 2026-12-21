-- Background runs ("Re-check", "Fetch missing covers"): a generation number
-- in each step job, so that a step queued before Pause is ignored after
-- Resume, which queues a new one (no second chain of steps).
ALTER TABLE recheck_run ADD COLUMN gen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE cover_fetch_run ADD COLUMN gen INTEGER NOT NULL DEFAULT 0;
