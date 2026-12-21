*SynLibris design · Part I: Business*

# Feature overview

Everything SynLibris does, grouped by what the user wants to achieve. The details are in the chapters linked in the last column.

| Area | Features | Chapter |
|---|---|---|
| Adding items | Live barcode scanning (ISBN, EAN, UPC) one item after another, photo of a printed ISBN, title-page photo for books without an ISBN, record catalogue numbers, catalogue search, cover photo; manual entry only as the last resort | [Adding items](04-adding-items.md) |
| Finding things | Cover grid and list, full-text search tolerant of typos and missing Polish letters, filters, sorting, item detail with history | [Library, search, statuses and reports](05-library-search-and-reports.md) |
| Statuses and marks | Collection status (in library, lent out, borrowed, former), reading status (not read, read partially, read), 1–5 heart rating, favourite star | [Library, search, statuses and reports](05-library-search-and-reports.md) |
| Reports | Counts by type, language, decade, publisher, location; reading per year; loans; data quality; custom SQL reports; CSV/XLSX export of any list | [Library, search, statuses and reports](05-library-search-and-reports.md) |
| Lending | Lend out and borrow in, friends entered by hand, return dates, in-app reminders, prepared reminder messages | [Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md) |
| Shared lists | Show the library or a wishlist to friends through a QR code (a wishlist also as a link): read-only, searchable web page, valid for a set time, no app or account needed | [Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md) |
| Wishlist | Each person's own, private list of wanted items, shared as a QR code or a link with a "Where to buy" search | [Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md) |
| Family | Owner and member roles, per-person marks, who-did-what history, activity feed | [Family members and activity](07-family-and-activity.md) |
| Your data | Import from other apps with dry run and undo, exports (backup zip, JSON, CSV, XLSX, Goodreads, StoryGraph, My Library, Libib), a checked daily copy for Hyper Backup, restore | [Import, export, backup and restore](08-import-export-backup.md) |
| Metadata | Automatic details and covers from national catalogues, Open Library, MusicBrainz, Discogs | [Metadata and cover sources](09-metadata-and-cover-sources.md) |

## Media types

Books are the main focus. CDs, vinyl, cassettes and **films on physical media (VHS, VCD, DVD, Blu-ray)** are supported from v1. Games come later; the data model already allows them.

## Clients

- **Android app**: the main way to add items and the everyday companion (scan, browse, lend). Online only: it works whenever the phone can reach the NAS at the address and port the owner sets in the web UI and the pairing QR code carries, and shares nothing with other apps.
- **Web UI** on the NAS, **for the owner only**: desktop browsing, bulk editing, imports, exports, reports, backups, settings and administration. Family members have no web UI login.

---
[Index](README.md) · [← Review of existing apps](02-market-review.md) · [Adding items: scanning, photos, no-barcode items →](04-adding-items.md)
