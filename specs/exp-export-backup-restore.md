# Export, backup and restore

**Prefix**: EXP · **Version**: 0.1 · **Status**: Approved · **Design**: [08](../design-docs/08-import-export-backup.md)

## Scope

Exports in open formats (the data belongs to its owner), the documented JSON format, importing an export into an empty library, clearing all data, automatic backups and restore. Exports are owner-only and made in the web UI on DSM; the app has no export, and there is no export or backup through the API for scripts. An export is for exchanging data with other programs; backup and restore are Hyper Backup's job (decided 2026-12-15: "the backup for Hyper Backup is in case of disaster and should serve to restore. The export is to interchange files with other systems, so it's a separate thing").

## Requirements

### Exports

### EXP-010 Full JSON export
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#json-the-open-format-of-the-library)

The NAS MUST export everything needed to rebuild the library except image files (family accounts without passwords or phones, items, copies, people, locations, statuses, marks of every family member, friends with their contact details, loans, every family member's wishlist, history) as one zip: `library.json` (UTF-8, pretty-printed) and `history.ndjson` (one change per line), with stable UUIDs, ISO 8601 dates, ISO 639 languages and ISBN-13 without hyphens. Covers are referred to by file name.

Built (0.1.0-35): Settings → Export and data → Full export downloads `synlibris-export-<date>.zip` with `library.json`, `history.ndjson`, `schema.json` and `README.txt`. Everything is read in one read transaction. Fields keep the stored column names; deleted items are included with `deleted_at`. `items.ndjson` was dropped (decided 2026-12-15: one zip).

**Acceptance**
- Given a JSON export imported into an empty SynLibris, then the library is identical (round-trip test in CI).

### EXP-020 Documented, versioned schema
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#json-the-open-format-of-the-library)

Every JSON file MUST start with `{"format": "synlibris", "schema_version": N, "exported_at": …}` (in `history.ndjson`, its first line); the JSON Schema MUST be published in the repository and included in every export (`schema.json`). Within a major version fields are only added; the importer MUST read every older version.

Built (0.1.0-35): `backend/internal/exchange/schema.json` (JSON Schema 2020-12, schema_version 1), embedded in the binary and written into every export; a test validates an export against it.

**Acceptance**
- Given an export, then it validates against the shipped `schema.json`.

### EXP-030 Personal data options
**Priority**: Must · **Milestone**: M4 · **Status**: Withdrawn (decided 2026-12-15: "let's not go too far with privacy": wishlists and friends' details are exported in full, without ticking or placeholders) · **Design**: [08](../design-docs/08-import-export-backup.md#json-the-open-format-of-the-library)

Withdrawn text: friends' contact details MUST be included only when the owner ticks it; a "without personal data" option MUST replace friends' names with placeholders.

### EXP-040 CSV and XLSX
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#export)

The NAS MUST export one row per copy (title, people, publisher, year, identifiers, media type, location, tags, status, loan status) as CSV and XLSX, and SHOULD offer a Goodreads-compatible CSV.

Built (0.1.0-35): one row per copy of every item that is not deleted, 36 columns (also edition, format, pages, runtime, series, condition, prices, value, who has it and the due date, notes, ids). CSV is UTF-8 with a byte-order mark so Excel shows national letters; XLSX is written by SynLibris itself (no third-party library), header row bold, frozen and filterable. In the CSV, a text that a spreadsheet would run as a formula (it starts with `=`, `+`, `-` or `@` and is not a number) gets a leading apostrophe, which the import takes off again; files for other library apps are left as they are. Goodreads CSV: books, one row per item, in Goodreads' own export columns (since 0.1.0-40, which added `Book Id` and `Author l-f`), with the owner's reading status (shelf), rating, date read and favourite. Tags do not exist yet; they get a column when they are built.

### EXP-050 Filtered export
**Priority**: Should · **Milestone**: M4 · **Status**: Withdrawn (decided 2026-12-15: "no, full export") · **Design**: [08](../design-docs/08-import-export-backup.md#export)

Withdrawn text: any list or report in the web UI SHOULD be exportable as CSV, XLSX or JSON.

### EXP-060 Export through the API and backup folder
**Priority**: Should · **Milestone**: M4 · **Status**: Withdrawn (decided 2026-12-15: export on DSM only, no backup or export by API, and no export file next to the Hyper Backup copy) · **Design**: [08](../design-docs/08-import-export-backup.md#json-the-open-format-of-the-library)

Withdrawn text: the JSON export SHOULD also be available at `GET /api/v1/export?format=json` with the owner's credentials and in the `backups/` folder.

### Backup and restore

### EXP-070 Daily checked copy for DSM backups
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#backup)

Backups follow the Synology way: DSM's Hyper Backup (and Snapshot Replication on Btrfs) back up the `synlibris` shared folder and keep the versions. The NAS MUST refresh one consistent SQLite copy in `synlibris/backups/` every day at a time the owner sets (shortly before the Hyper Backup task), open each new copy and run `PRAGMA integrity_check` before it replaces the previous one, never delete a copy by itself, and show "Last good backup: <time>" in the web UI; a failed check, or a copy more than 2 days old, MUST show a warning in the web UI and the app.

**Acceptance**
- Given a corrupted copy, then the web UI shows a warning the next day.
- Given any number of days, then SynLibris has deleted no copy in `backups/`.

Built (0.1.0-28, decided 2026-12-12: "adjust the app's way of backup to the Synology way and configure this in Hyper Backup"): versions and their rotation are Hyper Backup's job; SynLibris keeps no rotation and never deletes a copy. Every day at the time set in Settings → Backups (default 02:30, set shortly before the Hyper Backup task) it replaces one consistent copy, `backups/synlibris-hyperbackup.db`, made with `VACUUM INTO` and checked before it replaces the previous one, with a manifest (`.json`: app and schema version, item count, SHA-256). Pre-upgrade, manual and before-restore copies are made the same way. The web UI shows the last good copy and the list in Settings → Backups, and a warning on every page when the copy for Hyper Backup failed its check or is more than 2 days old. Covers need no copy: they are files in the same shared folder. The phone app shows the same warning at the top of Library on the owner's phone only (decided 2026-12-21: only the owner can fix it, in the web UI), read from `/health`, whose backup details go to the owner only.

### EXP-080 Full backup archive
**Priority**: Must · **Milestone**: M4 · **Status**: Withdrawn (decided 2026-12-15: backup and restore stay the Hyper Backup way; an export is for exchanging data, not a backup) · **Design**: [08](../design-docs/08-import-export-backup.md#export)

Withdrawn text: the web UI MUST offer a `.synlibris.zip` with the database snapshot, covers and photos, and `manifest.json` (app version, schema version, checksums), optionally encrypted with a passphrase.

### EXP-090 Restore
**Priority**: Must · **Milestone**: M4 · **Status**: Partly implemented (restoring a single loan from history is not built) · **Design**: [08](../design-docs/08-import-export-backup.md#restore)

The owner MUST be able to restore any listed backup (date, size, item count); the current database MUST first be saved as `before-restore-<date>`. A restore button in the web UI and restoring an uploaded archive are withdrawn (decided 2026-12-15: restore stays the Hyper Backup way). A single item or loan MUST be restorable from history without a full restore. On a reinstall the wizard MUST detect an existing `SynLibris` shared folder or ask for an archive.

**Acceptance**
- Given a restore, then the previous state can itself be restored from `before-restore-<date>`.
- Given a package install over a `synlibris` shared folder that holds a library, then its owner and password are kept and the wizard's owner fields may stay empty.

Built in 0.1.0-27: a DSM administrator stops the package, puts `restore.txt` (the snapshot's file name) in the shared folder and starts the package; the restore runs before the database opens, removes the old database's `-wal`/`-shm` files, refuses a damaged copy or one from a newer schema, and reports in `restore-result.txt`. `synlibrisd restore [name]` lists or restores from the command line.

### EXP-100 Help with DSM backups
**Priority**: Should · **Milestone**: M5 · **Status**: Partly implemented (the steps are in the shared folder's README.txt and Settings → Backups; the install wizard only mentions restoring, without links into DSM) · **Design**: [08](../design-docs/08-import-export-backup.md#backup)

The install wizard SHOULD explain, with links into DSM, how to set up Snapshot Replication and Hyper Backup (with client-side encryption for cloud targets) for the `SynLibris` folder.

### EXP-110 API keys in backups
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#backup)

The owner's API keys MUST be in every backup, encrypted (decided 2026-12-12). The encryption key stays in the package's own folder, outside the shared folder; a copy of it, encrypted with a key derived from the owner's password (Argon2id), MUST be kept in the database and renewed whenever the password is set. After a restore on another NAS, the API keys MUST open again at the owner's first sign-in; until then each such key MUST show as "cannot be read" in Settings → Sources and in health, and the source counts as having no key.

**Acceptance**
- Given a database restored with a new key file, when the owner signs in, then the saved keys work again without being entered.
- Given the owner's password was reset and the old one is lost, then the keys show "cannot be read" and can be entered again.

### Import and clearing

### EXP-120 Import of a SynLibris export
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#json-the-open-format-of-the-library)

The owner MUST be able to import a SynLibris export (the zip, or `library.json` alone without history) in the web UI into an **empty** library (no item, location, person, friend, loan, wish or history entry). Before importing, the web UI MUST show what the file holds and whether the library is empty. Ids, dates, marks and history MUST be kept; the export's owner becomes this NAS's owner, family members keep their ids (an account is created without phones where it does not exist); a cover file that is not in the shared folder is left out, so "Fetch missing covers" can find it again. Merging into a library that is not empty is not offered. An export may unpack to at most 64 MB of `library.json` and 100 MB of history (NFR-060).

**Acceptance**
- Given an export, when all data is cleared and the export imported, then a new export is identical apart from `exported_at` (test).
- Given a library that is not empty, then the import is refused with a hint to clear all data first.

### EXP-130 Clear all data
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented (decided 2026-12-15) · **Design**: [08](../design-docs/08-import-export-backup.md#export)

The owner MUST be able to delete all library data in the web UI, guarded twice: the owner types `DELETE`, and a checked copy of the database (reason `before-clear`) is made first; if the copy fails its check nothing is deleted. Cleared: items, copies, people, locations, marks, friends, loans, wishlists, history, import batches, re-check and cover runs, shared lists and their queued jobs. Kept: accounts, paired phones, settings, API keys, the catalogue cache and cover files.

**Acceptance**
- Given any other word than `DELETE`, then nothing is deleted.
- Given a clear, then `backups/` holds a checked `…-before-clear.db` that restores the previous library.

### EXP-140 API keys in an export
**Priority**: Should · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#json-the-open-format-of-the-library)

The full export MUST NOT contain API keys unless the owner ticks it, and the web UI MUST then warn strongly ("only if you know what you are doing") and ask for a second tick (decided 2026-12-15). Keys are written in plain text under `api_keys`; an import saves them encrypted.

### EXP-150 Other apps' formats
**Priority**: Should · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#export)

The NAS SHOULD export the library in the CSV columns of My Library (books; English or Polish headers, as the importer reads them, IMP-010) and Libib (every item) (decided 2026-12-15), and as a CSV for The StoryGraph (books) (decided 2026-12-16).

Built (0.1.0-35): My Library columns are those of a real My Library export (5 December 2026); Libib columns follow its published CSV layout (`item_type`, `title`, `creators`, `ean_isbn13`, `upc_isbn10` …), with the owner's reading status, rating and date read. Neither has been tried in those apps yet.

Built (0.1.0-40): StoryGraph CSV. The StoryGraph imports Goodreads' export format; its bulk import template (checked 16 December 2026) has exactly Goodreads' 24 export columns, so both files use that header (`Book Id`, `Title`, `Author`, `Author l-f` … `Read Count`, `Owned Copies`), dates as yyyy/mm/dd. The StoryGraph file always fills the columns it requires (Author is "Unknown" when an item has no author; My Rating 0 when unrated; Read Count 0 or 1) and gives Owned Copies as 1 or 0. Favourites go to the `favorites` shelf in Bookshelves. Not tried in Goodreads or The StoryGraph yet.

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
