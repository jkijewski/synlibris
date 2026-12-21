-- Covers: source link, "Fetch missing covers" run (design 09, LKP-130, LKP-150, LKP-160)
ALTER TABLE catalog_item ADD COLUMN cover_source_url TEXT;
ALTER TABLE catalog_item ADD COLUMN cover_checked_at TEXT;      -- last time a missing-cover run found nothing
ALTER TABLE catalog_item ADD COLUMN cover_sources_tried TEXT;   -- JSON {source: date tried}
CREATE TABLE cover_fetch_run (
  id TEXT PRIMARY KEY,
  state TEXT NOT NULL CHECK (state IN ('running','paused','cancelled','done')),
  media_type TEXT,               -- filter; NULL = all
  added_after TEXT,              -- filter on created_at; NULL = none
  added_before TEXT,
  include_checked INTEGER NOT NULL DEFAULT 0,
  pace_seconds INTEGER NOT NULL,
  total INTEGER NOT NULL,
  checked INTEGER NOT NULL DEFAULT 0,
  found INTEGER NOT NULL DEFAULT 0,
  found_by TEXT NOT NULL DEFAULT '{}',   -- JSON {source: n}
  skipped TEXT NOT NULL DEFAULT '{}',    -- JSON {source: reason} for the current day
  cursor TEXT NOT NULL DEFAULT '',       -- last item id handled
  started_by TEXT NOT NULL,
  started_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  finished_at TEXT
);
