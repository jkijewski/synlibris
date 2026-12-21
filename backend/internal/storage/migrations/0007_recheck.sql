-- "Check catalogues again": the owner's slow re-lookup of items already in
-- the library, filling empty fields or overwriting catalogue fields (LKP-180).
CREATE TABLE recheck_run (
  id TEXT PRIMARY KEY,
  state TEXT NOT NULL CHECK (state IN ('running','paused','cancelled','done')),
  mode TEXT NOT NULL CHECK (mode IN ('append','overwrite')),
  scope TEXT NOT NULL CHECK (scope IN ('all','filter','selected')),
  scope_note TEXT NOT NULL DEFAULT '',   -- the filter as the owner set it, for the progress screen
  pace_seconds INTEGER NOT NULL,
  total INTEGER NOT NULL,
  position INTEGER NOT NULL DEFAULT 0,   -- next recheck_item.pos to handle
  retries INTEGER NOT NULL DEFAULT 0,    -- postponements of the item at position
  counts TEXT NOT NULL DEFAULT '{}',     -- JSON {result: n}
  started_by TEXT NOT NULL,
  started_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  finished_at TEXT
);
-- The items of a run, fixed when it starts; result rows of the last run only.
CREATE TABLE recheck_item (
  run_id TEXT NOT NULL REFERENCES recheck_run(id) ON DELETE CASCADE,
  pos INTEGER NOT NULL,
  item_id TEXT NOT NULL,
  result TEXT,                           -- updated, unchanged, not_found, no_code, other_item, postponed, deleted
  fields TEXT,                           -- JSON list of changed fields
  source TEXT,
  checked_at TEXT,
  PRIMARY KEY (run_id, pos)
);
