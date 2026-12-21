*SynLibris design · Part I: Business*

# Review of existing apps

## My Library (Android, `com.vgm.mylibrary`, developer Julien Keith)

This is most likely the "My Library" app meant in the request: over a million downloads, rating about 4.8 on roughly 70k ratings, free and without ads.

| Area | What it does |
|---|---|
| Media | Books first. Music (CD and vinyl) added in v2.2.0, Movies left beta in v2.2.1 (autumn 2026). |
| Adding | Barcode scan, ISBN entry or keyword search. Fills title, author, cover, summary, date and publisher. |
| Metadata sources | Google Books, Amazon and similar, according to its store listing. Results depend on those services. |
| Organising | Sort by title, author, category, read/unread. Wishlist, search, simple statistics, in-app cover cropping. |
| Data | Export as CSV and Excel (XLSX); import accepts only its own export. |
| Sync | No server or cloud sync is advertised. A 2026 review reports books not moving to a new phone. Data is effectively bound to one device. |

Takeaways for SynLibris: the scan flow and simplicity are what people like. The weak point is single-device storage: the CSV and XLSX exports are open, but they are a one-way snapshot, not a way to share or sync the library. SynLibris should import My Library's CSV and XLSX exports so moving over is painless.

## Libib (Android, iOS, web; cloud service)

| Area | What it does |
|---|---|
| Media | Books, movies, music, video games and board games, mixed in one collection. |
| Plans | Basic free up to 5,000 items and 100 collections. Pro $9/month or $99/year up to 100,000 items. |
| Sync | Cloud account, synced across phone apps and the web. |
| Lending | Pro only: circulation, holds, patrons, self check-out kiosk. |
| Data | CSV import and export on all plans; REST API on Pro. |

Takeaways: Libib is the closest match to the SynLibris idea (phone scanner + central catalogue), but the central catalogue sits in someone else's cloud and lending is behind a subscription. SynLibris puts the same structure on the user's NAS, and should import Libib CSV.

## NeverTooManyBooks (Android, open source, GPL-3.0)

A heavily rewritten fork (2018) of the classic Book Catalogue app. Books and comics only.

- Many metadata sources that can be enabled and ordered: Google Books, Open Library, ISFDB, national libraries (BnF, DNB, KB.NL), **Bibliotece.pl (Polish)**, Amazon (increasingly blocked), comics sites (StripInfo, Bedetheque, LastDodo), WikiData for ISSN.
- Imports Book Catalogue, Goodreads CSV and Calibre CSV.
- Syncs with a Calibre Content Server.

Takeaways: the configurable, ordered provider chain is the right model, and SynLibris copies it on the server side. Its source list also confirms that Polish and other national catalogues are worth supporting directly.

## Others worth knowing (from general knowledge, not re-checked for this draft)

- **CLZ Books / CLZ Music (Collectorz)**: paid subscription, very good barcode databases of their own, sync through their "CLZ Cloud". Shows the value of a strong music database, but it is proprietary.
- **Openreads**: open-source, local-only reading tracker; no server.
- **GCstar / Tellico**: desktop collection managers (books, music, films) with many lookup plugins; the data model for mixed media is a useful reference.
- **Koillection** and similar self-hosted collection managers: web-only, usually Docker-only, no dedicated scanner app.

## What SynLibris takes from the review

| Feature | Source of the idea | SynLibris v1 |
|---|---|---|
| One-tap scan and add | My Library, Libib | Yes |
| Continuous batch scan of a shelf | Libib, CLZ | No: one after another with "Scan next" (batch mode dropped 2026-12-15) |
| Mixed media in one catalogue | Libib, My Library 2.2 | Books, CDs, vinyl, cassettes and films (physical media) in v1; games later |
| Ordered, configurable metadata providers | NeverTooManyBooks | Yes, on the server |
| Lending without a subscription | (gap in Libib Basic) | Yes |
| Central sync across devices | Libib (cloud) | Yes, to the user's NAS |
| Physical location (room / bookcase / shelf) | Libib Pro, CLZ | Yes |
| Import from other apps | all | My Library CSV and XLSX, Libib CSV, Goodreads CSV, generic CSV |

---
[Index](README.md) · [← Vision, goals and users](01-vision-and-goals.md) · [Feature overview →](03-feature-overview.md)
