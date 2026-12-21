*SynLibris design · Part II: Functions*

# Import, export, backup and restore

## Export

An export is for using the data in other programs; it is not a backup. Backup and restore are Hyper Backup's job (see Backup below). The maintainer, 2026-12-15: "the backup for Hyper Backup is in case of disaster and should serve to restore. The export is to interchange files with other systems, so it's a separate thing."

| Export | Contents | Use |
|---|---|---|
| **Full export (JSON, zip)** | `library.json` with everything in the library: family accounts (no passwords or phones), items, copies, people, locations, collection status, everyone's reading marks, ratings and favourites, friends with their contact details, loans, everyone's wishlist; `history.ndjson` with the change history; `schema.json`; a README. API keys only when the owner ticks them | Processing with other tools (`jq`, Python, spreadsheets, databases), long-term archive in an open format, moving to another app, moving the library to another NAS (import below) |
| **Spreadsheet (XLSX and CSV)** | One row per copy: title, people, media type, publisher, year, codes, series, status, why and when it left, location, condition, prices, who has it and until when, notes | Spreadsheets, printing, sharing a list |
| **Goodreads CSV** | Books in Goodreads' export columns, with the owner's shelf, rating, date read and favourite | Moving reading history to Goodreads and similar services |
| **StoryGraph CSV** | The same columns, with every column The StoryGraph requires filled | Moving reading history to The StoryGraph |
| **My Library CSV** | Books in the columns of My Library's export (English or Polish headers) | Going back to My Library, or any tool that reads its files |
| **Libib CSV** | Every item in Libib's columns | Moving to Libib |

Every export holds the whole library (no filtered export, decided 2026-12-15). Exports are made on the NAS and downloaded only from the owner's web UI on DSM (Settings → Export and data). The phone app has no export or share function, so library data never passes through other phone apps, and there is no export or backup through the API for scripts.

**Import of an export.** A full export (the zip, or `library.json` alone) can be imported into an **empty** library: the web UI first shows what the file holds and whether the library is empty. Ids, dates, marks and history are kept; the export's owner becomes this NAS's owner; family members keep their ids and get an account without phones where they have none. Covers come back when their files are still in the shared folder; otherwise "Fetch missing covers" finds them again. Merging into a library that is not empty is not offered.

**Clear all data.** Deletes items, copies, people, locations, marks, friends, loans, wishlists, history, import batches, re-check and cover runs and shared lists. The owner types `DELETE` to confirm, and a checked copy of the database (`…-before-clear.db` in `backups/`) is made first, so a clear can be undone with the usual restore. Accounts, paired phones, settings, API keys, the catalogue cache and cover files stay. Together with the import this is how a library moves to a new NAS without the database file, or starts afresh after testing.

## JSON: the open format of the library

The data belongs to its owner, not to the app. Every piece of information SynLibris holds can be taken out as JSON and processed with other tools, without SynLibris running and without asking anyone.

- **Complete**: a full JSON export contains everything needed to rebuild the library except the image files (they stay in the shared folder, and the JSON refers to them by file name). Importing a SynLibris JSON export into an empty SynLibris gives back the same library (a round-trip test in CI checks this).
- **Documented and stable**: the schema is published as a JSON Schema file in the repository (`design-docs/` until the user documentation exists, then `docs/`) and inside every export (`schema.json`). Field names are plain English (`title`, `authors`, `isbn13`, `location`, `loans`), values use standard formats (ISO 8601 dates, ISO 639 language codes, ISBN-13 without hyphens), and IDs are stable UUIDs, so exports from different dates can be compared or merged.
- **Versioned**: each file starts with `{"format": "synlibris", "schema_version": 1, "exported_at": …}`. Fields are only added within a major version; a change that removes or renames anything raises the version, and the importer still reads every older version.
- **Easy to process**: one JSON document for the whole library (`library.json`) and the history as NDJSON (one change per line, `history.ndjson`), pretty-printed and UTF-8, in one zip. Field names are the stored column names; a field without a value is left out.
- **Where it is available**: only as a download in the owner's web UI on DSM. It is not written to `backups/` and not offered through the API for scripts (decided 2026-12-15).
- **Personal data**: friends' contact details and everyone's wishlist are in the export, without options (decided 2026-12-15: "let's not go too far with privacy"). API keys are left out unless the owner ticks them after a strong warning; then they are in plain text, and an import saves them encrypted again.
- **Built (0.1.0-35)**: package `exchange`; each module reads, loads and clears its own tables. The schema is `backend/internal/exchange/schema.json` (JSON Schema 2020-12), embedded in the binary and put into every export; a test validates an export against it and checks that clear + import gives back the same export.

## Import

**Supported sources**: My Library (CSV or XLSX export), Libib CSV, Goodreads CSV, LibraryThing TSV, NeverTooManyBooks / Book Catalogue CSV, Calibre CSV, CLZ CSV, Discogs collection CSV export, SynLibris JSON or backup archive, and any other CSV, XLSX or JSON (an array of objects) through column or field mapping.

**Built (0.1.0-44, decided 2026-12-17: "imports from the same formats as exports, also Lubimyczytać")**: CSV, TSV and XLSX; recognised and pre-mapped: SynLibris' own spreadsheet (one row per copy: all media types, copy details, lent and borrowed copies with their loans, former copies), My Library (Polish or English headers), Goodreads' export, The StoryGraph's own export (and our Goodreads-style file), Libib (books, music, films; games left out), and Lubimyczytać. Lubimyczytać has no export of its own (only a CSV import; its forum says not to expect one), so its readers use community exporters ("Książkowy eksporter" for Chrome, `lc-export.js`) that write Goodreads' columns with Polish shelves and 1–10 ratings; SynLibris recognises them by the shelves or the file name. Decisions (decided 2026-12-18): books only on a "want to read" shelf are not imported (not owned, and not put on the wishlist); loans in a SynLibris file are recreated and friends not on the list yet are added by name (Undo removes both); items already in the library can also get their empty fields filled from the file; reading state, date read and rating become the importing owner's marks (only where the owner has none), ratings scaled to 1–5 hearts; a rating never makes a book a favourite. Books without an ISBN in the file are looked up by title and author like bad ISBNs (IMP-080).

**Import wizard (web UI)**
1. **Upload** the file. The format is detected from its columns.
2. **Map columns**. Known formats are pre-mapped; for others, the user picks which column is title, author, ISBN and so on. A preview shows the first 10 rows as they will be imported.
3. **Dry run**. A summary such as "1,240 new, 37 already in the library (same ISBN), 12 possible duplicates (similar title and author), 5 rows with errors". Each group can be opened and decided: skip, merge, or import as a new copy.
4. **Enrich (optional)**. Tick "complete missing data and covers from catalogues". The import itself finishes at once; metadata and **cover searches run afterwards, asynchronously**, as jobs in the background queue on the NAS. They never go out as a burst:
   - one job at a time per source, through the same per-source rate limit and daily budget as single scans (1 request per second, lower where the free limit requires it; see [Metadata and cover sources](09-metadata-and-cover-sources.md));
   - cover downloads (Open Library covers, e-ISBN PDFs, Cover Art Archive) count against their own host's limit, separately from the metadata calls;
   - a source that answers 429 or 503 is paused with growing back-off and its `Retry-After` respected; if it reaches its daily budget, the rest of its jobs wait for the next day, while the other sources continue;
   - scans from the phone go ahead of import jobs, so the app stays fast during a big import;
   - the cache is checked first, so an interrupted or repeated import doesn't ask again.

   About 250 books take roughly 10–20 minutes, 1,000 books about 1 hour, never triggering a block. The web UI shows progress ("Covers: 112 of 252, Google Books paused until tomorrow"), and the import can be cancelled or resumed; books appear in the library immediately and get their covers as the jobs finish.
5. **Verify against the catalogues** (always on for ISBN, title and authors). Each imported book is checked against the main sources (BN and e-ISBN for Polish ISBNs, then DNB, BnF and Open Library by registration group; [Metadata and cover sources](09-metadata-and-cover-sources.md)). This runs in the same background queue and within the same rate limits as enrichment, never as a burst. For each book the result is one of:
   - **Match**: ISBN, title and authors agree. Differences that are only formatting don't count: case, accents, punctuation, a trailing ` /`, "Surname, Name" vs "Name Surname", subtitle present or not (compared on the folded text, [C4 level 4](13-c4-l4-code-data-model-and-api.md)). Nothing to decide.
   - **Discrepancy**: the catalogue record for that ISBN has a clearly different title or different authors (for example the file says *Biochemia Harpera* by "Robert Mureay", the catalogue says Robert K. Murray), or the ISBN belongs to another book altogether.
   - **Not found**: no source knows the ISBN, or the ISBN is missing or invalid; the book is then searched by title and author, and any candidates are offered.

   **Fixing diacritics and national letters (any language)**: imported titles and names often lose their national letters, for example *Dluga droga*, *Furia wikingow*, *Fabryka Slow* (Polish), *Konigsberg* for *Königsberg*, *Les Miserables* for *Les Misérables*, *Capek* for *Čapek*. The check works for every language and uses the **book's language** when it is known (from the catalogue record, the import file, or the ISBN registration group as a hint), because that tells which letters to expect: ą ć ę ł ń ó ś ź ż for Polish, ä ö ü ß for German, é è ê ç for French, č š ž ř for Czech, and so on. Rules:
   - When the catalogue value differs from the imported one **only** in diacritics or national letters (compared on the folded text, where `ł`, `ß`, `ø` and similar letters that Unicode doesn't decompose are folded by an explicit table), SynLibris takes the catalogue's spelling automatically: it is the same text, written correctly. No decision is needed; a summary lists the restored titles and names with one-tap undo per item, and the history records it.
   - It never goes the other way: a correct spelling in the import is never replaced by a catalogue value that lacks the letters.
   - If no catalogue matches, the text is kept as imported. When the book's language uses national letters but the title or names contain none of them (for a Polish title of several words, for example), the item is marked "possibly missing national letters" in the data quality report ([Library, search, statuses and reports](05-library-search-and-reports.md)) for a later look.
   - Encoding damage (mojibake such as `SĹĂlw`) is repaired before this step (see "My Library CSV" below).

   Discrepancies are collected in a **Review differences** list in the web UI (the owner can work through it any time; books are already in the library meanwhile). Each entry shows the imported value next to the catalogue value, field by field (ISBN, title, authors), with the source named, and the owner chooses per field: **Keep from import**, **Use catalogue value**, or edit by hand. Bulk buttons apply one choice to all remaining entries of a kind ("use catalogue authors where only spelling differs"). Nothing is overwritten without a decision; every choice is recorded in the item's history and can be changed later. Fields the import didn't have (publisher, year, cover) are simply filled in from the catalogue.

6. **Import**. Everything is written in one batch with an `import_batch` id. **Undo import** removes the whole batch for 30 days.

**My Library CSV (checked against a real export, 5 December 2026)**

The owner's export of 252 books shows what the importer must handle. The file is UTF-8 with commas and quoted fields, and its column names follow the app's language (Polish here), so the importer recognises both the Polish and the English header sets.

| My Library column (PL / EN) | SynLibris field | Notes from the real file |
|---|---|---|
| Tytuł / Title | `title` (+ `subtitle`) | 19 titles end with ` /` (copied from library catalogue records) and 4 carry a `[KSIĄŻKA]` suffix; both are trimmed |
| Autorzy / Authors | people with role *author* | Comma-separated, but some cells mix in other names (a translator or a publisher in the author field); after import the catalogue lookup supplies the proper author list |
| Serie / Series | `series` | Empty in this export |
| Kategorie / Categories | tags | 54 rows; free text, often joined subject headings |
| Data publikacji / Published | `published_year` | Mixed formats: `2003`, `01/01/2019`, `01/2003`; only the year is kept (`01/01/…` is My Library's "unknown day") |
| Wydawca / Publisher | `publisher` | Often doubled (`Bellona Bellona`); duplicates are collapsed |
| Stron / Pages | `pages` | `0` means unknown |
| ISBN | identifiers | See below |
| Przeczytane / Read, Przeczytane fragmenty / Read parts | reading status of the importing person | All "Nie" (no) in this file; `? - ?` means no data |
| Komentarze / Comments | `notes` | Empty here |
| Streszczenie / Summary | `description` | 5 rows |
| Ścieżka okładki / Cover path | cover | 6 rows, paths inside the phone (`/MyLibrary/Images/Books/241.png`); the images are not in the CSV, so covers come from catalogues, a cover photo, or a My Library backup zip if one is uploaded with it |

ISBN quality in this file: 233 of 252 are valid ISBN-13 or ISBN-10 (18 with hyphens, 19 in ISBN-10 form; both are normalised). The rest go to the **dry-run review** instead of failing the import:

- 9 without any ISBN (older books, a songbook): imported by title, then looked up by title and author.
- 5 with a typo in the prefix (`918…`, `987…`, `387…` instead of `978…`), and 3 with a wrong check digit or an extra digit: shown as "ISBN looks mistyped"; the wizard suggests the corrected number when the fix is unambiguous and a catalogue confirms it.
- 1 with an OCLC number instead of an ISBN: kept as an identifier of that type.
- 1 that isn't a book (pen refills): flagged "not a book?" for the owner to skip.
- Mojibake from older My Library versions (`Fabryka SĹĂlw` for *Fabryka Słów*) in 7 rows: repaired by re-decoding (UTF-8 read as Windows-1250) before import.
- Possible duplicates: two *Encyklopedia Gdyni* rows with different ISBNs and two identical *Poczet królów i książąt polskich* rows; the dry run asks whether they are two copies or one item.

About 220 of the ISBNs are Polish (group 83), so enrichment goes mostly to BN and e-ISBN: at 1 request per second about 10–15 minutes for the whole file.

Discogs collection import uses the user's own Discogs export file, not the API, to stay within Discogs' limits.

## Backup

Three layers, so no single failure loses the library:

| Layer | What | Where | Retention |
|---|---|---|---|
| 1. **Copy for Hyper Backup** (automatic) | One SQLite copy, `backups/synlibris-hyperbackup.db`, replaced every day at the time set in Settings → Backups (shortly before the Hyper Backup task); `VACUUM INTO`, consistent while the app runs, opened and checked before it replaces the previous one, with a manifest. Also made before every upgrade, restore and "Clear all data", and by hand | `synlibris` shared folder → `backups/` | One daily copy; SynLibris deletes nothing, the versions are Hyper Backup's |
| 2. **Btrfs snapshots** (recommended) | Snapshot Replication on the `SynLibris` shared folder | Same NAS | e.g. hourly for 2 days, daily for 30 days |
| 3. **Off-site** (recommended) | Hyper Backup task for the `SynLibris` shared folder | A USB disk or another NAS (for example at family or friends). A cloud target (Synology C2, B2, S3) only with Hyper Backup client-side encryption switched on, so the provider sees nothing readable ([Security and privacy](15-security-and-privacy.md)) | As set in Hyper Backup |

- The install wizard offers to create layers 2 and 3. It cannot configure them by itself, so it shows the steps with links into DSM.
- After each backup, the copy is opened and checked (`PRAGMA integrity_check`). A failed check, or no good copy for 2 days, shows a warning on every page of the web UI (the phone app's warning comes later).
- Settings → Backups shows "Last good backup", the list of copies, the daily copy time, a button for an extra copy and how to restore.
- Why layer 1 exists: the live database is three files (`synlibris.db`, `-wal`, `-shm`) that change while SynLibris runs. Snapshot Replication takes an atomic Btrfs snapshot, which SQLite survives like a power cut. Hyper Backup copies files one by one and DSM offers packages no "pause before backup" hook, so its copy of the live files is not guaranteed consistent; the daily copy in `backups/` always is. Backups follow the Synology way (decided 2026-12-12): Hyper Backup schedules and keeps versions; SynLibris only provides the consistent copy and never deletes one.
- API keys travel in the backups only encrypted: the key file stays outside the shared folder, and the database holds that key encrypted with the owner's password (EXP-110). After a restore on another NAS the keys open at the owner's first sign-in.
- Before every package upgrade, `preupgrade` makes an extra backup and keeps it until the next successful start.
- The phone is **not** a backup. It holds no library data, only its device token and a small cover-thumbnail cache.

## Restore

- **Web UI → Backups**: a list of all app backups with date, size, item count and check, and the steps to restore one. There is no restore button in the web UI and no restore of an uploaded archive (decided 2026-12-15: restore stays the Hyper Backup way).
- **Single item or loan**: the item history (`change_log`) shows previous values and can restore a deleted or overwritten item without a full restore.
- **From an app backup (built)**: stop SynLibris in Package Center, put `restore.txt` with the backup's file name in the shared folder, start SynLibris. The current database is saved as a `before-restore` copy first, the old `-wal`/`-shm` files are removed, and the outcome is written to `restore-result.txt`. `synlibrisd restore` does the same from the command line. 
- **New NAS or reinstall**: restore (or keep) the `synlibris` shared folder first, then install the package and leave the wizard's owner fields empty: the existing owner and password are kept.
- **Disaster**: restore the `synlibris` shared folder with Hyper Backup, install the package, then restore `synlibris-hyperbackup.db` as above if the live database fails to open or was caught mid-write. On start SynLibris checks the schema and runs any migrations; a database from a newer version is refused. In DSM, recreate the reverse-proxy rules (app port, shared lists port) or restore them with Hyper Backup's system configuration. A new NAS has a new certificate, so phones must be paired again.

---
[Index](README.md) · [← Family members and activity](07-family-and-activity.md) · [Metadata and cover sources →](09-metadata-and-cover-sources.md)
