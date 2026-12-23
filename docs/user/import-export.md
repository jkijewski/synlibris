# Import and export

## Import from another app

**Import** in the web UI takes a file from another catalogue app, shows a preview, then adds the items and looks them up in the catalogues slowly in the background to fill in details and covers.

| Source | File |
|---|---|
| SynLibris | its own spreadsheet export (XLSX or CSV) or the full JSON export |
| My Library | the CSV export |
| Libib | the CSV export (books, music, films; games are skipped) |
| Goodreads | the "Export library" CSV |
| The StoryGraph | the CSV export |
| Lubimyczytać | a CSV from a community exporter (Lubimyczytać has no export of its own; the Import page explains how) |
| Anything else | a CSV or XLSX with a header row: you choose which column is the title, author, ISBN and so on |

Books only on a "want to read" shelf are not owned, so they are not imported. Rows with a broken ISBN are repaired when the catalogues leave no doubt (a typing error, or the only edition that fits); everything else waits in the **Bad ISBN report**, where **Use** accepts a proposal. Friends and loans in the file come along where the format has them.

A file can be at most 50 MB and 2 million cells (rows × columns); split a larger one.

An import can be paused and resumed, and **Undo** removes everything that one import added.

## Export

**Settings → Export and data** makes a file of the whole library on the NAS for you to download:

| Export | For |
|---|---|
| Full export (JSON in a zip) | everything, with a schema, the history, all wishlists and friends' details; API keys only after a warning and a second tick |
| XLSX or CSV | spreadsheets |
| Goodreads, The StoryGraph, My Library, Libib | moving to those apps |

The data is yours: exports are not limited in any way. They are for using the data elsewhere and are **not backups**; for those see [Backups and restore](backups.md).

## Moving to another NAS

Either restore the shared folder with Hyper Backup on the new NAS ([Backups](backups.md)), or install SynLibris there, use **Load an export** with the full export (the new library must be empty), and pair the phones again. Ids, dates and history are kept.

## Clear all data

**Clear all data** deletes every item, copy, person, place, friend, loan, wishlist, the history and shared lists. Type `DELETE` to confirm. SynLibris makes a checked copy of the database first, so it can be undone with a restore.
