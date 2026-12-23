# Import

**Prefix**: IMP · **Version**: 0.1 · **Status**: Approved · **Design**: [08](../design-docs/08-import-export-backup.md#import)

## Scope

The owner's import wizard in the web UI: formats, column mapping, dry run, clean-up of the data, background enrichment, verification against the catalogues with a review list, and undo. Restoring a backup is in [EXP](exp-export-backup-restore.md).

## Requirements

### Wizard

### IMP-010 Supported formats
**Priority**: Must (My Library, SynLibris JSON, generic CSV), Should (others) · **Milestone**: M4 · **Status**: Partly implemented (CSV, TSV and XLSX: SynLibris spreadsheet, My Library, Goodreads, The StoryGraph, Libib, Lubimyczytać, generic; not yet LibraryThing, NeverTooManyBooks, Calibre, CLZ, Discogs, JSON arrays) · **Design**: [08](../design-docs/08-import-export-backup.md#import)

The NAS MUST import My Library CSV and XLSX (Polish and English headers), SynLibris JSON and backup archives, and any CSV, XLSX or JSON array through column mapping; it SHOULD recognise Libib CSV, Goodreads CSV, LibraryThing TSV, NeverTooManyBooks/Book Catalogue CSV, Calibre CSV, CLZ CSV and Discogs collection CSV.

It MUST read back every table format SynLibris exports (EXP-040, EXP-150: the spreadsheet as CSV or XLSX, Goodreads, StoryGraph, My Library, Libib; decided 2026-12-17) and SHOULD recognise The StoryGraph's own export and Lubimyczytać files. Lubimyczytać has no export of its own: its readers use community exporters ("Książkowy eksporter", `lc-export.js`) that write Goodreads' columns with Polish shelves and ratings from 1 to 10; the web UI says how to get the file.

- **SynLibris spreadsheet**: one row per copy; rows with one Item ID are copies of one item; all media types; other people with their roles; copy status, location, condition, purchase date and price, value, copy notes; a lent or borrowed copy gets its loan back with the friend named (added to the friends list when no friend has that name); a former copy keeps its reason and date.
- **Libib**: `item_type` gives the media type (book; music → CD; movie → DVD); games are not imported; `copies` gives that many copies; `price` is the purchase price; `length` is pages for books and minutes otherwise.
- **Shelves** (decided 2026-12-18): a book only on a "want to read" shelf (Goodreads/StoryGraph `to-read`, Lubimyczytać *Chcę przeczytać*) is not owned and is not imported, nor put on the wishlist; the dry run lists these rows. Read and currently-reading shelves become the reading state.
- **Marks**: reading state, date read and rating become the importing owner's marks where the owner has none yet; ratings become 1–5 hearts (1–10 halved, rounded up); a rating never makes a book a favourite.

**Acceptance**
- Given the synthetic My Library fixture (NFR-150), then the format is detected and pre-mapped without user input.
- Given each table format SynLibris exports, then importing it into an empty library gives back the items (the spreadsheet also the copies and loans).
- Given a Lubimyczytać file with "Przeczytane", "Teraz czytam" and "Chcę przeczytać" rows and a 9/10 rating, then the first two are imported as read and partly read, the third is left out, and the rating is 5 hearts.

### IMP-020 Upload, map, preview
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

The wizard MUST detect the format from columns (and, for Lubimyczytać, from its shelves or the file name), pre-map known formats, let the owner map unknown columns, and preview the first 10 rows as they will be imported. Files (CSV, TSV or XLSX) are limited to 50 MB and 2 million cells (about 55,000 copies in SynLibris' own spreadsheet).

### IMP-030 Dry run
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

Before writing, the wizard MUST show a summary (new, already in the library by same identifier or, for a SynLibris file, the same item id, possible duplicates, rows with problems, rows left out, loans to recreate), and each group MUST be decidable: already in the library → skip, add another copy, or fill the item's empty fields from the file (decided 2026-12-18: nothing with a value changes; Undo does not empty them again, the item's history shows the change); duplicates in the file → two copies of one item or one item; rows with problems → import as they are or skip. A suggested ISBN correction (IMP-050) is taken only when the owner ticks it for that row.

**Acceptance**
- Given two identical rows, then they are listed as possible duplicates with "two copies or one item?".

### IMP-040 Commit and undo
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

The import MUST be written in one batch with an import batch id, and **Undo import** MUST remove the whole batch for 30 days: the items it created and the copies it added are deleted (restorable like any deleted item), the loans it recreated are removed with the friends it added that have no other loans, and its queued lookups are dropped. Items appear in the library at once.

**Acceptance**
- Given an import of 252 rows is undone on day 29, then the library is as before the import.

### Clean-up

### IMP-050 Identifier clean-up
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

The NAS MUST normalise ISBN-10/13 with or without hyphens; mark numbers with a wrong prefix (`918`, `987`, `387`), wrong check digit or extra digit as "ISBN looks mistyped" and suggest a correction only when it is unambiguous (for a wrong prefix: the `978`/`979` form, with the check digit recomputed when the typed one no longer fits); the owner accepts it in the dry run and the background lookup then confirms it with a catalogue; keep other identifiers (OCLC, LCCN, ASIN) with their type; flag "not a book?" rows (not for music and films, whose barcodes are not ISBNs); import rows without ISBN by title, and look books without an ISBN up by title and author in the background like a bad ISBN (IMP-080): the only fitting edition is taken, several go to the report.

**Acceptance**
- Given an ISBN starting with `918` whose `978…` form is a valid ISBN, then that corrected ISBN is suggested for the owner to accept, and it is used only if ticked.
- Given a typo with two possible corrections, then no correction is suggested.

### IMP-060 Text clean-up
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

The NAS MUST repair mojibake (UTF-8 read as Windows-1250 and similar) before anything else; where the broken text lost bytes, a word is repaired from the correctly spelled words elsewhere in the same file when exactly one matches. It MUST also trim trailing ` /` and `[KSIĄŻKA]`-style shop tags (also when broken), `(Polish Edition)`-style suffixes and a shop-style ` - Author Name` tail when the name is one of the row's authors; split `Title : subtitle`; take `(Series, #n)` from a title as series and number; collapse doubled publishers (`Bellona Bellona`, `Bosz "Bosz"`, an abbreviated repeat such as `Nowe Wydawnictwo Polskie. Nowe Wydaw. Polskie`) and drop a `Brand:` prefix; keep only the year from mixed date formats; and treat `0` pages as unknown.

**Acceptance**
- Given `Fabryka SĹĂlw`, then the title becomes `Fabryka Słów`.

### Enrichment and verification

### IMP-070 Asynchronous enrichment within limits
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

Completing missing data and covers MUST run as background jobs after the import: one job at a time per source, within each source's rate and daily budget (LKP-070, LKP-080), cache first, cover hosts counted separately, scans from phones ahead of import jobs. Each imported item gets one lookup through the normal provider chain (LKP-030); empty fields and details are filled, and a cover is queued when one is found. When a source is offline, paused or out of budget, the item waits as "waiting for a source" until the owner resumes. The web UI MUST show progress per batch (checked, found, not found, no ISBN, waiting, covers) with the sources that answered, and allow pause and resume: pause drops the queued lookups, resume queues those not done yet.

**Acceptance**
- Given 252 books, then no source receives more than 1 request per second at any time, and progress reads like "246 / 250 checked · 226 found · 4 waiting for a source · Covers: 39 / 250".
- Given an import is paused and resumed, then cached lookups are not repeated.

### IMP-080 Verification against catalogues
**Priority**: Must · **Milestone**: M4 · **Status**: Partly implemented (Review differences list pending; bad-ISBN repair and report implemented; the rest is planned for 1.1) · **Design**: [08](../design-docs/08-import-export-backup.md#import)

ISBN, title and authors of every imported book MUST be checked against the main sources (by registration group), in the same queue and limits. Formatting-only differences (case, accents, punctuation, trailing ` /`, name order, subtitle) count as a match. Real differences go to a **Review differences** list showing imported vs catalogue value per field with the source; the owner chooses per field Keep from import, Use catalogue value, or edits; bulk choices are possible. Nothing is overwritten without a decision; decisions are in history. Missing fields are filled from the catalogue without asking.

**Bad ISBNs** (decided 2026-12-09): a row whose ISBN is mistyped or unreadable, that no catalogue knows, or that the catalogues give as another book (neither title nor author fits) MUST be looked up by its title and author. An item without a valid ISBN gets the edition found when the choice is safe (the typing fix confirmed by title and author, an edition a typo or two away from the imported digits, or a single fitting edition when nothing readable was imported). Any other edition, and any change to a valid ISBN, is only proposed. The import's **Bad ISBN report** lists repaired rows, proposals with a Use button, and unresolved rows with the editions of that title and author; a valid ISBN of another book fills nothing. "Check bad ISBNs again" reruns the repair for an earlier import.

**Acceptance**
- Given author "Robert Mureay" and the catalogue's "Robert K. Murray", then a review entry shows both.
- Given only "Surname, Name" vs "Name Surname", then no review entry.
- Given ISBN `9188392856144` imported for "Bogaty ojciec, biedny ojciec" by Robert Kiyosaki, then the item gets `9788392256144` and the report shows it as repaired.
- Given a valid ISBN that the catalogues give as another book, then the item keeps it, nothing is filled from it, and the report proposes the edition found by title and author.

### IMP-090 Restoring national letters (any language)
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

When a catalogue value differs from the imported one only in diacritics or national letters (compared on folded text), the NAS MUST take the catalogue spelling automatically, list it in a summary with one-tap undo, and record it in history; it MUST NEVER replace a correct spelling with one lacking the letters. This applies to title, subtitle, original title, publisher, series and people; an imported value that is still broken by mojibake after IMP-060 is replaced by the catalogue value. Without a match, an item whose language uses national letters but whose title has none MUST be marked "possibly missing national letters".

**Acceptance**
- Given `Dluga droga` and BN's `Długa droga`, then the title becomes `Długa droga` without a review entry.
- Given `Konigsberg` and DNB's `Königsberg`, then the same for German.
- Given imported `Władca` and a catalogue `Wladca`, then the imported value is kept.

### IMP-100 Real-data test file stays private
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

The owner's real My Library export MUST NOT be committed to the repository; tests use a synthetic fixture reproducing its problems.

## Open points

- A My Library backup with covers may follow; its format is not known yet.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
- 0.1, 2026-12-18 (in place): imports from every exported table format, StoryGraph's own export, Libib media and copies, Lubimyczytać; XLSX; want-to-read rows left out; loans recreated; "fill empty fields"; books without ISBN looked up by title (NAS 0.1.0-44, API 1.13).
