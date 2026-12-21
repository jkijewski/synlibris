-- Lending and borrowing (LEND-010..090, design 06 and 13): the family's own
-- friends list, entered by hand, and loans of copies in both directions.
CREATE TABLE lend_friend (
  id TEXT PRIMARY KEY,
  name TEXT,          -- NULL once deleted: history shows "deleted contact" (LEND-020)
  name_folded TEXT,
  phone TEXT,
  email TEXT,
  note TEXT,
  channel TEXT NOT NULL DEFAULT '' CHECK (channel IN ('','sms','email')),
  created_by TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);

CREATE TABLE lend_loan (
  id TEXT PRIMARY KEY,
  copy_id TEXT NOT NULL,
  item_id TEXT NOT NULL,
  direction TEXT NOT NULL CHECK (direction IN ('out','in')),
  friend_id TEXT NOT NULL REFERENCES lend_friend(id),
  started_on TEXT NOT NULL,                 -- YYYY-MM-DD, NAS local date
  due_on TEXT,                              -- YYYY-MM-DD; NULL = no date
  reminders INTEGER NOT NULL DEFAULT 1,     -- 0 = never "due soon" or "overdue"
  due_soon_days INTEGER NOT NULL DEFAULT 3, -- "due soon" this many days before
  note TEXT,
  last_reminded_at TEXT,
  created_by TEXT,
  created_at TEXT NOT NULL,
  returned_at TEXT,
  returned_by TEXT,
  return_condition TEXT CHECK (return_condition IS NULL OR return_condition IN ('poor','average','good','excellent','new')),
  closed_reason TEXT,                       -- returned, or why the copy left (lost, …)
  version INTEGER NOT NULL DEFAULT 1,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX lend_loan_one_open ON lend_loan(copy_id) WHERE returned_at IS NULL;
CREATE INDEX lend_loan_open ON lend_loan(returned_at, due_on);
CREATE INDEX lend_loan_friend ON lend_loan(friend_id);
CREATE INDEX lend_loan_item ON lend_loan(item_id);
