-- SynLibris schema 1 (M1). Tables are prefixed by the module that owns them.

CREATE TABLE identity_user (
  id TEXT PRIMARY KEY,
  role TEXT NOT NULL CHECK (role IN ('owner','member','guest')),
  name TEXT NOT NULL,
  email TEXT,
  phone TEXT,
  password_hash TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE UNIQUE INDEX identity_one_owner ON identity_user(role) WHERE role = 'owner' AND deleted_at IS NULL;

CREATE TABLE identity_session (
  token_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES identity_user(id),
  csrf TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL
);

CREATE TABLE identity_login_failure (at TEXT NOT NULL);

CREATE TABLE identity_device (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES identity_user(id),
  name TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  paired_at TEXT NOT NULL,
  last_used_at TEXT
);

CREATE TABLE identity_pairing_code (
  code_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES identity_user(id),
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  used_at TEXT
);

CREATE TABLE catalog_item (
  id TEXT PRIMARY KEY,
  media_type TEXT NOT NULL,
  title TEXT NOT NULL,
  title_sort TEXT NOT NULL,
  subtitle TEXT, original_title TEXT, publisher TEXT, published_year INTEGER,
  language TEXT, edition TEXT, format_detail TEXT, pages INTEGER, runtime INTEGER,
  description TEXT, notes TEXT, series_name TEXT, series_number TEXT,
  cover_path TEXT, cover_source TEXT,
  extra TEXT NOT NULL DEFAULT '{}',
  entered_by_hand INTEGER NOT NULL DEFAULT 0,
  never_expose INTEGER NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1,
  created_by TEXT,
  updated_by TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE INDEX catalog_item_sort ON catalog_item(title_sort, id);
CREATE INDEX catalog_item_created ON catalog_item(created_at);

CREATE TABLE catalog_identifier (
  item_id TEXT NOT NULL REFERENCES catalog_item(id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  value TEXT NOT NULL,
  PRIMARY KEY (item_id, kind, value)
);
CREATE INDEX catalog_identifier_value ON catalog_identifier(value);

CREATE TABLE catalog_person (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  name_folded TEXT NOT NULL UNIQUE
);

CREATE TABLE catalog_contributor (
  item_id TEXT NOT NULL REFERENCES catalog_item(id) ON DELETE CASCADE,
  person_id TEXT NOT NULL REFERENCES catalog_person(id),
  role TEXT NOT NULL,
  position INTEGER NOT NULL,
  PRIMARY KEY (item_id, person_id, role)
);

CREATE TABLE catalog_location (
  id TEXT PRIMARY KEY,
  parent_id TEXT REFERENCES catalog_location(id),
  name TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE catalog_copy (
  id TEXT PRIMARY KEY,
  item_id TEXT NOT NULL REFERENCES catalog_item(id) ON DELETE CASCADE,
  status TEXT NOT NULL CHECK (status IN ('in_library','lent_out','borrowed','former')),
  former_reason TEXT CHECK (former_reason IS NULL OR former_reason IN ('sold','given_away','lost','discarded','returned_to_owner')),
  former_date TEXT, former_to TEXT, former_price REAL,
  location_id TEXT REFERENCES catalog_location(id),
  condition TEXT CHECK (condition IS NULL OR condition IN ('poor','average','good','excellent','new')),
  purchase_date TEXT, purchase_price REAL, current_value REAL, notes TEXT,
  version INTEGER NOT NULL DEFAULT 1,
  created_by TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE INDEX catalog_copy_item ON catalog_copy(item_id);

CREATE TABLE catalog_field_source (
  item_id TEXT NOT NULL REFERENCES catalog_item(id) ON DELETE CASCADE,
  field TEXT NOT NULL,
  provider TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  PRIMARY KEY (item_id, field)
);

CREATE TABLE reading_mark (
  item_id TEXT NOT NULL REFERENCES catalog_item(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES identity_user(id),
  status TEXT CHECK (status IS NULL OR status IN ('not_read','partly','read')),
  progress TEXT, finished_on TEXT, note TEXT,
  rating INTEGER CHECK (rating IS NULL OR rating BETWEEN 1 AND 5),
  favourite INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (item_id, user_id)
);

-- Search (SRCH-010..030): folded text, word index, vocabulary, trigram index.
CREATE VIRTUAL TABLE search_fts USING fts5(
  item_id UNINDEXED, title, people, series, other, notes,
  tokenize = 'unicode61 remove_diacritics 2', prefix = '2 3'
);
CREATE VIRTUAL TABLE search_vocab USING fts5vocab(search_fts, 'row');
CREATE VIRTUAL TABLE search_trigram USING fts5(item_id UNINDEXED, text, tokenize = 'trigram');

CREATE TABLE audit_change (
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  entity TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  item_id TEXT,
  op TEXT NOT NULL,
  old_json TEXT,
  new_json TEXT,
  changed_at TEXT NOT NULL,
  user_id TEXT,
  device_id TEXT
);
CREATE INDEX audit_change_item ON audit_change(item_id, seq);

CREATE TABLE lookup_cache (
  provider TEXT NOT NULL,
  key TEXT NOT NULL,
  status INTEGER NOT NULL,
  body BLOB,
  fetched_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  PRIMARY KEY (provider, key)
);

CREATE TABLE lookup_source_budget (
  source TEXT NOT NULL, day TEXT NOT NULL, used INTEGER NOT NULL,
  PRIMARY KEY (source, day)
);

CREATE TABLE lookup_source_state (
  source TEXT PRIMARY KEY,
  enabled INTEGER,
  daily_budget INTEGER,
  position INTEGER,
  paused_until TEXT,
  backoff_seconds INTEGER NOT NULL DEFAULT 0,
  last_test_at TEXT,
  last_test_result TEXT
);

CREATE TABLE lookup_credential (
  source TEXT PRIMARY KEY,
  secret_enc BLOB NOT NULL,
  hint TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE platform_settings (section TEXT PRIMARY KEY, json TEXT NOT NULL);

CREATE TABLE platform_idempotency (
  key TEXT NOT NULL, user_id TEXT NOT NULL, status INTEGER NOT NULL, body BLOB NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY (key, user_id)
);

CREATE TABLE platform_job (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  payload TEXT NOT NULL,
  state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','running','done','failed')),
  attempts INTEGER NOT NULL DEFAULT 0,
  run_after TEXT NOT NULL,
  last_error TEXT,
  created_at TEXT NOT NULL
);
CREATE INDEX platform_job_queue ON platform_job(state, run_after);
