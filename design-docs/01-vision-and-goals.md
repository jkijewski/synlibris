*SynLibris design · Part I: Business*

# Vision, goals and users

## What SynLibris is for

SynLibris is an **inventory of a home library**: the books, CDs, vinyl records, cassettes and films (VHS, VCD, DVD, Blu-ray; physical copies only) a family owns (games may follow later). It keeps one shared, complete record of the collection on the family's own Synology NAS, and the family adds to it and looks things up with their phones.

It answers the everyday questions about the collection:

- **What do we have?** A catalogue of every item with its cover, author or artist, publisher or label, year and edition, searchable even with typos.
- **Where is it?** The room, bookcase and shelf of each copy.
- **Who has it?** Books lent to friends with their return dates, books borrowed from others (marked as not ours), and reminders when something is due.
- **Do I already have this?** Checked in seconds by scanning a barcode, for example in a bookshop or at a flea market, so nothing is bought twice.
- **Have I read it, and did I like it?** Reading status, a 1–5 rating and favourites for each family member.
- **What happened to it?** A history of who added, lent, sold or gave away each item, including the ones no longer in the collection.
- **What would I like?** A wishlist that can be turned into a gift suggestion for family and friends.

Adding items should be quick: scan a barcode, photograph a printed ISBN or title page, and the details are filled in from national library catalogues. This also works for books and records from the 1950s–80s that have no barcode. The data stays private and in the family's hands: no cloud account, no tracking, and full export at any time.

## Goals

1. Backend runs natively on Synology DSM 7.2+ as an `.spk` package (no Docker required), first on x86_64 (the owner's DS220+), with ARM (aarch64) models added before publication.
2. Android app is a thin client: it scans ISBN / EAN / UPC barcodes with the camera, or sends a photo of a printed ISBN or title page to the NAS for text recognition, and adds the item in one or two taps. "Scan next" adds a whole shelf one item after another.
3. Metadata comes first from national catalogues (Biblioteka Narodowa and the Polish ISBN agency e-ISBN for Polish items; DNB and BnF for German and French ones), which are far more detailed than the general services, and then from Open Library, Google Books, MusicBrainz and Discogs.
4. **No tracking**: no telemetry, analytics or vendor SDKs from Microsoft, Google or anyone else, in the package or the app; no cloud AI. Catalogue API lookups are the only outside traffic, carrying just an ISBN, barcode or title ([Security and privacy](15-security-and-privacy.md)).
5. The data belongs to its owner, not to the app: one SQLite file plus a covers folder in a DSM shared folder, so Hyper Backup and Snapshot Replication protect it, and a complete, documented JSON export (plus CSV and XLSX) is always available for processing with other tools.
6. Family members use the phone app; the owner also has a small web UI served by the package for administration, imports, bulk editing and reports.
7. An online phone app that talks to the NAS directly, through the address and port the owner sets in the web UI and the pairing QR code carries, and shares nothing with other apps or services on the phone.

## Non-goals for v1

- E-book file management or reading (Calibre-Web and similar already do this).
- Multi-tenant or public hosting. This is a household app with a handful of users.
- An iOS app.
- Streaming or digital video files; films are physical copies only.
- Games (later).
- Selling or price tracking.

## Users and roles

| Who | Role in SynLibris | Uses |
|---|---|---|
| **Owner** | Everything: catalogue, lending, settings, users, backups, restore | Android app, web UI |
| **Family member** | Adds, edits, lends, borrows, removes; own reading status, ratings and favourites | Android app only |
| **Visitor** (not a user) | Anyone who scans a shared-list QR code. Anonymous, no name, nothing to type: scan, and the list is on the screen. Read-only, for a limited time | Phone browser |
| **Friend** (not a user) | Borrows from or lends to the family; has no account. Exists only as a contact entered by hand | Receives reminders and gift suggestions that a family member sends themselves; can open a **shared list** in a browser by scanning a QR code, for a limited time |

## Guiding principles

1. **Private by design, no tracking**: no telemetry, analytics or vendor SDKs (Microsoft, Google or anyone else). Only catalogue lookups leave the home ([Security and privacy](15-security-and-privacy.md)).
2. **Thin phone, smart NAS**: the phone scans and shows; lookups, text recognition, search and storage live on the NAS.
3. **National catalogues first**: Polish and other national library data is more detailed than global services ([Metadata and cover sources](09-metadata-and-cover-sources.md)).
4. **The data belongs to the user**: one database file and a covers folder on the NAS, open export formats, layered backups.
5. **Works without a barcode**: items from the 1950s–80s can be added from a photo or by catalogue number.
6. **The phone app is a closed window onto the NAS**: it is online only (one address and port set by the owner), keeps no copy of the library, and never hands data to other apps or services (no share sheet, no SMS/email/calendar intents, no cloud backup). The single exception is a **Copy** button for prepared reminder and gift texts, used only when the user taps it.

---
[Index](README.md) · [Review of existing apps →](02-market-review.md)
