*SynLibris design · Part II: Functions*

# Library, search, statuses and reports

## Phone screens

1. **Pairing**: scan the pairing QR code that the owner shows in the web UI. QR code is the only way to pair; there is no typed URL, code or password.
2. **Library**: grid or list of covers; filters for media type, tag, location, read status, on loan; sorting; full-text search on the NAS (results as you type).
3. **Scan**: live barcode scanning, the photo button and the purpose switch ([Adding items](04-adding-items.md)).
4. **Item detail**: all metadata, copies and locations, tracklist for music, history, loans; edit; "re-fetch from…" menu; replace cover with a camera photo. The **Details** page also shows the **cover licence notes**: where the cover came from, when, and any restrictions on it ([Metadata and cover sources](09-metadata-and-cover-sources.md#cover-licence-notes)).
5. **Loans**, 6. **Wishlist** (under More; the person's own, private list): see [Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md).
7. **Settings**: account and this phone (name, unpair), the address in use (read-only; it comes from the pairing QR code), default location. The default loan period is one setting for the whole family, in the owner's web UI (Settings → Lending).

## Collection status

Each copy has a status that says whether the item is on the shelf now:

| Status | Meaning | Extra fields |
|---|---|---|
| **In library** | My copy, at home | location |
| **Lent out** | My copy, at a friend's place (set automatically by an open loan) | loan |
| **Borrowed** | Someone else's book at my place | lender, due date ([Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md)) |
| **Former** | No longer here | reason: *sold, given away, lost, damaged/discarded, returned to owner*; date; optional "to whom" and price |
| **Wishlist** | Not owned yet, wanted. Not a copy status: each person has their own, private wishlist entries, on a screen of their own ([Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md#wishlist)) | optional note, where seen, price, priority |

- The **library screen has a status switch** at the top: **In library** (default; includes lent-out books, marked with an arrow) · **Lent out** · **Borrowed** · **Former** · **All**. The wishlist has its own screen. The choice is remembered.
- **Removing** a book asks why: *Sold*, *Gave away*, *Lost*, *Discarded*, or *Delete the record* (for a mistake). Everything except the last keeps the item as **Former**, with its history, reading status and rating.
- Former items stay useful: scanning a book in a shop says "You had this, sold in 2019", and reports can show what was sold or given away and when.
- Counts, value and shelf reports use **In library + Lent out** by default.

**Never expose** (a flag, separate from the status): for very rare or valuable items the family prefers to keep private. Such an item is visible only to the owner and family members. It never appears in shared lists (not even through the per-share Options) or in anything a visitor can reach. Owner and members can set it; changes are recorded in the history. It is still part of the owner's full JSON export and backups, because that data belongs to the owner.

## Reading status, rating and favourite

Reading status is kept per user, so each family member has their own:

| Status | Meaning | Extra fields |
|---|---|---|
| **Not read** (default) | Not started | – |
| **Read partially** | Started, or read only some chapters or stories | Optional progress: page number or percentage, and a note such as "only stories 1–5" |
| **Read** | Finished | Optional date finished (month and year are enough), and a rating |

- On the phone, the status is set with one tap on a 3-way switch on the item page, or by long-pressing a cover in the library list.
- The library has a filter for the three statuses, and a small mark on the cover (empty, half-filled, or full circle).
- Reports: books read per year, partially read books, and "not read" books by shelf, for picking the next one.
- For music and films the same field reads as "not listened/watched, partially, listened/watched", and it can be hidden for those media types in settings.
- Borrowed-in books ([Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md)) keep their reading status after they are returned, so the history shows what was read from friends' shelves.
- Imports map other apps' values: Goodreads "to-read" → not read, "currently-reading" → read partially, "read" → read; My Library read/unread → read / not read.

| Mark | How it looks | Notes |
|---|---|---|
| **Rating** | **1–5 hearts** ♥♥♥♥♡ | Optional; tap a heart to set, tap again to clear |
| **Favourite** | A **star** ★ toggle on the cover | A separate star rather than a heart, so it can't be mixed up with the 5-heart rating. Favourites get their own filter and can be pinned to the top of the library |
| **Reading status** | Not read / Read partially / Read | See above |

Each family member has their own marks. The item page shows mine first, and the others' as small avatars ("Anna ♥♥♥♥♥ ★, read").

## Locations (optional)

Where a copy stands is **optional** and is just a **text label** such as "B3" or "Living room, top shelf": no room › bookcase › shelf tree (decided 2026-12-15). A family that doesn't want it never sees it: until the first label exists, the location field, filters and the Move purpose are hidden, and nothing asks for one. When used:
- the place is kept per **copy**; a lent-out copy keeps its place (where it goes back to);
- owner and members create labels as they go (typing a new name when saving a copy creates it; "b3" and "B3" are one label), or in the web UI under Settings → Locations, where labels are renamed (renaming to another label's name merges them) and deleted when empty;
- right after adding an item, the app offers an optional, unobtrusive "Where?" with the last place one tap away; each phone can switch the question off;
- a **Move** purpose on the scan screen ([Adding items](04-adding-items.md)) puts scanned items on a chosen label (picked from the list or typed);
- the library filters by place; places never appear in shared lists. Printed QR shelf labels are not planned for now.

## Series, multi-volume works and box sets

- **Volumes with their own ISBN** (an encyclopedia, a novel in two volumes, a numbered series): one item per volume, linked by **series** with a number (one series per item; catalogues fill it from the series fields of their records). The web UI's **Series** page lists every series with what the family has and the missing numbers ("Encyklopedia Gdyni: have 1–2"), the item page shows the other volumes, and the library filters by series. Only whole numbers are checked (Roman numerals too). When the family enters how many volumes a series has, the volumes after the last one owned are shown greyed. Spellings that differ only in case or accents are one series; Rename merges others.
- **Box set with its own code** (a 3-CD box, a DVD collection, a boxed book set with its own ISBN or EAN): added as **one item of type box**, holding the list of its parts (title, number, ISBN or code, author or director), filled from the catalogue where possible and edited by hand. Part titles are found by search. It is lent, moved and counted as one.
- **Box set without its own code**: its parts are added one by one and grouped as a series.
- The catalogues decide in most cases: if the scanned code returns a set record, it becomes a box; if it returns a single volume, a volume.

## Value and condition

Each copy has optional fields, filled in by hand in the web UI or the app and never asked while scanning: **purchase price**, **current value** (both in the library currency set in Settings → Region, PLN by default, any ISO 4217 code; nothing is converted), **purchase date**, notes and **condition**: *poor · average · good · excellent · new*, the same words for every medium. Value is secondary: the library shows the sum of the listed copies in one small line ("Value: 120 zł, 2 of 3 copies have a value"); value reports add up only what was entered. All family members see values; shared lists never show them.

## Search

Search is one box that finds books by title, author, series, publisher, subject, notes and track titles, and forgives typos, missing Polish letters and wrong word endings ("Slaris Lme", "sienkewicz", "wladca piescieni" all work). It was tested on 6,727 real records; how it works is in [C4 level 4](13-c4-l4-code-data-model-and-api.md).

## Sorting, filtering and reports

- Sorting uses normal indexes on the folded columns (`title_sort`, `author_sort`), so sorting ignores accents. Leading articles ("The", "Der", "Le") and leading numbers can be skipped for sorting. Authors sort by surname (stored as "Lem, Stanisław").
- Filters (media type, language, location, tag, collection, read status, on loan, year range, publisher, acquired between dates) are plain SQL `WHERE` clauses on indexed columns, combined with the search above.
- Built-in reports, as SQL views shown in the web UI with CSV export:
  - counts and value by media type, language, decade of publication, publisher/label, location, tag;
  - books per author, series with missing volumes (from the series number);
  - items added per month, reading progress per year;
  - loans: currently out, overdue, history per borrower;
  - data quality: items without cover, ISBN, location or year; possible duplicates (same ISBN, or trigram-similar title and author); items entered by hand, with any catalogue match found by the monthly re-check.
- Custom reports: a read-only SQL console in the web UI for the owner, plus a "save as report" button, and export of any list to CSV or XLSX.
- For anything bigger, the database file can be opened read-only in any SQLite tool (DB Browser for SQLite, Datasette, LibreOffice Base).

## Web UI

A small single-page app (Svelte with Bootstrap styles, built to static files and embedded in the binary), opened from the DSM main menu icon or at `https://<nas>/synlibris/`, from the home network only. **Only the owner can sign in**; family members use the app. It offers:

- Table and cover-grid views with filters (media, status, place, series) and re-check of selected items; a **Series** page.
- Import / export, backup download.
- Users and devices: create accounts, show a pairing QR code, see each paired phone (name, account, last used) and **Unpair** it, and **Sources**: on/off, order, daily usage, keys and tokens with a **Test connection** button ([Metadata and cover sources](09-metadata-and-cover-sources.md)).
- **Covers → Fetch missing covers**: a slow background run that looks for covers for all items without one, within the sources' limits; start, pause, resume, cancel, progress ([Metadata and cover sources](09-metadata-and-cover-sources.md#fetch-missing-covers-owner-web-ui)).
- Loans dashboard and statistics.

---
[Index](README.md) · [← Adding items: scanning, photos, no-barcode items](04-adding-items.md) · [Lending, borrowing, wishlist and shared lists →](06-lending-borrowing-wishlist.md)
