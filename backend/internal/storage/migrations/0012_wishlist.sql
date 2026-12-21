-- Wishlist (WISH-010, WISH-040, design 06): each person's own, private list
-- of specific items they want. An entry is not a copy: it keeps the
-- catalogue record so it can join the library later in one step.
CREATE TABLE wish_entry (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,               -- whose wishlist; nobody else sees it (WISH-010)
  media_type TEXT NOT NULL,
  title TEXT NOT NULL,
  title_folded TEXT NOT NULL,
  people TEXT NOT NULL DEFAULT '',      -- first three, comma-separated
  people_folded TEXT NOT NULL DEFAULT '', -- folded names, '|' around each
  publisher TEXT,
  year INTEGER,
  edition TEXT,
  format TEXT,
  record TEXT NOT NULL,                -- the catalogue record (item input) for "Add to library"
  priority INTEGER NOT NULL DEFAULT 2 CHECK (priority BETWEEN 1 AND 3),
  note TEXT,                           -- shown to givers on a shared wishlist
  where_seen TEXT,                     -- private
  price TEXT,                          -- private, free text
  cover_path TEXT,
  cover_source TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  closed_at TEXT,                      -- NULL = on the list
  closed_reason TEXT CHECK (closed_reason IS NULL OR closed_reason IN ('got','removed')),
  closed_item_id TEXT,                 -- the library item that closed it
  closed_by TEXT
);
CREATE INDEX wish_entry_user ON wish_entry(user_id, closed_at);

-- Codes of an entry (ISBN-13, ISBN-10 as ISBN-13, EAN, UPC), for exact matches.
CREATE TABLE wish_code (
  entry_id TEXT NOT NULL,
  code TEXT NOT NULL,
  PRIMARY KEY (entry_id, code)
);
CREATE INDEX wish_code_code ON wish_code(code);
