-- More import formats (IMP-010, IMP-030): an import can
-- fill empty fields of items already in the library, recreate the loans of
-- a SynLibris file (adding friends by name) and leave out want-to-read rows.
-- Loans and friends an import added carry its batch, so Undo removes them.
ALTER TABLE import_batch ADD COLUMN filled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE import_batch ADD COLUMN loans INTEGER NOT NULL DEFAULT 0;
ALTER TABLE import_batch ADD COLUMN skipped INTEGER NOT NULL DEFAULT 0;
ALTER TABLE lend_loan ADD COLUMN import_batch TEXT;
ALTER TABLE lend_friend ADD COLUMN import_batch TEXT;
