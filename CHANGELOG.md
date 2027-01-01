# Changelog

All notable changes to SynLibris. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow [Semantic Versioning](https://semver.org/). One version covers the DSM package, the web UI and the Android app ([how releases are made](docs/development/release.md)).

## [Unreleased]

## [1.0.2] - 2027-01-01

Security and privacy release. No known vulnerability in a library led to it; both fixes come from a review of SynLibris's own code.

### Security

- When a catalogue could not be reached, the error sent to the family's phones could contain the owner's API key for it (Google Books, TMDB or fanart.tv). Error messages no longer contain web addresses, and messages saved earlier that held a key are cleared.
- Deleting a friend now also removes their name from the change history. Names of friends deleted earlier are removed with this update.

### Changed

- The database gets a small update when the package starts; the previous version of SynLibris cannot open it afterwards. The usual copy is made first.
- Android app: barcode library zxing-cpp updated to 3.2.3. Web UI build tools and Svelte updated to their current versions.

## [1.0.1] - 2026-12-23

Security release. No known vulnerability in a library led to it; all fixes come from a review of SynLibris's own code.

### Security

- Removing a family member now also ends the lists they shared. Until now their links stayed open until they expired. Links left by members removed earlier stop working with this update.
- Very large pictures can no longer fill the NAS's memory: pictures are processed one at a time, with a limit on the memory each may take.
- Import files (XLSX, CSV and SynLibris exports) that unpack to an enormous size are refused with a clear message instead of filling the memory.
- Wrong passwords are counted per device, and a sign-in started by another website is refused, so neither can lock the owner out on their own device.
- The CSV spreadsheet and the CSV of reports mark texts that look like formulas, so Excel or LibreOffice shows them as text. Importing the file into SynLibris gives the original text back.

### Changed

- Web UI build tools and Svelte updated to their current versions.
- The Android app has no changes of its own; it is rebuilt to share the version number.

## [1.0.0] - 2026-12-22

First public release.

### DSM package and owner web UI (REST API 1.14)

- Native DSM 7.2 package for x86_64 models; an armv8 (64-bit ARM) package is built too, but it is **experimental and completely untested**: the maintainer has no ARM Synology, so it has never run on ARM hardware. Reports are welcome.
- Library of books, CDs, vinyl, cassettes and films on physical media (DVD, Blu-ray, VHS, VCD): several copies per title, box sets, series with missing volumes, locations, value and condition, full change history.
- Look-ups by ISBN, EAN/UPC or catalogue number in national library catalogues first (Biblioteka Narodowa, e-ISBN, DNB, BnF, Library of Congress, BNE and more), then Open Library, Google Books, MusicBrainz, Discogs and TMDB; the owner chooses the order.
- Text recognition of covers on the NAS (PaddleOCR models, run by SynLibris's own pure-Go engine, no cloud).
- Covers from catalogues with their licence recorded, or photographed and straightened.
- Lending to friends and borrowing from them, due dates and reminders inside the apps; private wishlists; shared read-only lists through a link or QR code that expires.
- Basic reports (loans, genres, years, languages, media, missing data, top authors, value) with CSV, XLSX and print.
- Import from CSV/XLSX, My Library, Libib, Goodreads, The StoryGraph, Lubimyczytać and SynLibris's own export; export to the same formats and a full JSON archive.
- Web Add page: "Add manually" is offered from the start, not only after a search.
- Re-check of items against catalogues (fill empty fields or overwrite), fetch of missing or small covers.
- Hyper Backup-ready: a daily, checked database copy for Hyper Backup to keep; restore by dropping a file; a warning in the web UI, and on the owner's phone, when the copy failed its check or is over 2 days old.
- Optional plain HTTP at home (Settings → Connection → **Allow plain HTTP at home**): the web UI opens at `http://<NAS>/synlibris/` with no certificate warning, like DSM on port 5000. Off by default; the web UI still answers only the home network. The DSM main-menu icon now opens the HTTP address, and the page switches to HTTPS when the option is off. User guide: how to avoid the certificate warning, with plain HTTP or a DDNS name and Let's Encrypt. A sign-in over HTTP uses its own session cookie, so an earlier HTTPS sign-in in the same browser cannot block it.

### Android app

- Thin client for family members: scan barcodes, photograph covers, search, browse the library, lend and return, wishlist, shared lists.
- Pairs with the NAS through a QR code, pins the NAS certificate, uses the home address at home and the remote address only away from home.
- A cover photo taken to search by title is offered again as the item's cover (improved), instead of asking for a new photo.
- Asks only for the camera and network permissions; no tracking, no Google services.
