-- Import batches (IMP-040, IMP-070)
CREATE TABLE import_batch (
  id TEXT PRIMARY KEY,
  file_name TEXT NOT NULL,
  format TEXT NOT NULL,
  rows INTEGER NOT NULL,
  items INTEGER NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('running','paused','done','undone')),
  created_by TEXT NOT NULL,
  created_at TEXT NOT NULL,
  undone_at TEXT
);
CREATE TABLE import_item (
  batch_id TEXT NOT NULL REFERENCES import_batch(id),
  item_id TEXT NOT NULL,
  row INTEGER NOT NULL,
  created INTEGER NOT NULL,      -- 1: the import created the item; 0: it added a copy
  copy_id TEXT,
  enriched_at TEXT,
  result TEXT,                   -- found:<source>, not_found, no_code, postponed
  PRIMARY KEY (batch_id, item_id, row)
);
CREATE INDEX import_item_item ON import_item(item_id);
