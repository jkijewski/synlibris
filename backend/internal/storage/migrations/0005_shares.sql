-- Shared lists (SHARE-010..100): time-limited QR links for anonymous visitors.
-- The token itself is never stored, only its SHA-256 (SHARE-100), and no
-- visitor data: just how often a share was opened and when last.
CREATE TABLE share_link (
  id TEXT PRIMARY KEY,
  token_hash TEXT NOT NULL UNIQUE,
  kind TEXT NOT NULL CHECK (kind IN ('library','wishlist')),
  options TEXT NOT NULL,          -- JSON presentation options for this share
  created_by TEXT NOT NULL REFERENCES identity_user(id),
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,       -- UTC, second precision; valid while now < expires_at
  revoked_at TEXT,
  open_count INTEGER NOT NULL DEFAULT 0,
  last_opened_at TEXT
);
CREATE INDEX share_link_expiry ON share_link(expires_at);
-- Saved presentation defaults per person (design 06 "Presentation settings").
CREATE TABLE share_defaults (
  user_id TEXT PRIMARY KEY REFERENCES identity_user(id),
  json TEXT NOT NULL
);
