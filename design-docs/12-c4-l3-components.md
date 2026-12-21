*SynLibris design · Part IV: Architecture (C4)*

# C4 level 3: components

## Backend: modular monolith

One Go binary and one database, split inside into modules (Go packages) with clear boundaries. Microservices would only add operational weight on a home NAS. A modular monolith keeps the code organised and testable, and any module could still be moved out later.

```
backend/
  cmd/synlibrisd          main: serve, set-owner, backup, restore, health, version
  internal/
    app/                  wiring: one database, the job queue, the services and the hooks between them; housekeeping loop
    httpapi/              REST API on three local listeners (ADR 0003), home-network check for the web UI, shared-list page (sharepage/), OpenAPI contract test
    web/                  the built web UI (Svelte), embedded with go:embed
    identity/             owner, members, sessions, login lockout, devices, pairing codes
    catalog/              items, copies, people, series, locations, collection status, reading marks, "check in library", cover records; the queries behind the library list and reports
    search/               FTS5 + typo correction + trigram ([C4 level 4](13-c4-l4-code-data-model-and-api.md))
    lookup/               one file per source (BN, e-ISBN, DNB, BnF, national catalogues, Open Library, Google Books, Discogs, MusicBrainz, TMDB, Hardcover, TheAudioDB, fanart.tv) behind capability interfaces (code, catalogue number, search, enrich, prefix survey), routing by ISBN group and GS1 prefix, owner's order, merge, cache, budgets, back-off, outbound allow-list ([Metadata and cover sources](09-metadata-and-cover-sources.md))
    mediatype/            registry of media types and their families (books, music, films, other)
    recognition/          photo pipeline: barcode, ISBN/ISSN extraction, cover text (see below)
    ocr/                  pure-Go ONNX interpreter running the PaddleOCR models ([ADR 0004](adr/0004-pure-go-ocr-runtime.md))
    media/                photo and cover storage, EXIF rotation, thumbnails, straightening and colour correction of cover photos
    covers/               "Fetch missing covers" run, refresh of cached covers
    recheck/              "Re-check" run: items looked up again, fill empty fields or overwrite
    lending/              friends list and loans out and in: due soon / overdue, prepared reminder texts; copy statuses through the catalogue in the same transaction
    share/                shared lists: tokens, validity, presentation defaults, the allow-listed list JSON and covers by position
    wish/                 each person's own, private wishlist; an entry closes on "got it" through a catalogue hook in the same transaction
    importer/             import of files from other programs: parsing, clean-up, slow enrichment, bad-ISBN repair, undo
    exchange/             exports (JSON zip with schema, XLSX/CSV, Goodreads, StoryGraph, My Library, Libib), import of an export into an empty library, clear all data; owns no table: each module dumps, loads and clears its own
    reports/              the basic reports (loans, genres, years, languages, media, missing data, additions, locations, authors, value) as JSON, CSV and XLSX; owns no table, asks the catalogue and lending
    backup/               the daily checked copy for Hyper Backup, copies before upgrades, restore
    audit/                history of every change, undo, activity feed
    idempotency/          remembered answers for retried create requests (`Idempotency-Key`)
    jobs/                 job queue in SQLite, priorities, the shared life cycle of the owner's runs
    settings/, secrets/   settings sections; encrypted source keys
    diag/                 debug mode (NFR-200): keeps recognition photos for a while when the owner turns it on
    archtest/             tests that keep the module boundaries (table ownership, no database access in httpapi)
    qr/, platform/, storage/   QR codes; IDs, errors, text folding, best-effort logging; SQLite and numbered migrations
```

Rules that keep the boundaries:

- Each module is one Go package with a service type. A module calls another through that service or through a small interface it declares itself (for example `catalog.Enqueuer`, `covers.Lookup`), so it can be tested with fakes.
- Work that has to follow a change (enrichment, cover downloads) is queued as a job **in the same transaction** as the change (outbox), so a crash never leaves the catalogue and the queue out of step. There is no event bus.
- Each module owns its tables (prefixed: `catalog_*`, `lookup_*`, `identity_*` …) and no other module reads or writes them: other modules ask the owner's service (the catalogue's methods for them are in `catalog/facts.go`). The only exceptions are read-only joins of people's and devices' names, and the backup manifest's item count. A test (`internal/archtest`) enforces this ([ADR 0005](adr/0005-module-table-ownership.md)). Search keeps its own index tables.
- HTTP handling stays in `httpapi`, which has no database access of its own (checked by `archtest`); the modules know nothing about HTTP.
- When a change in one module must change another in the same transaction (a copy added closes the adder's wishlist entry; a copy removed closes its loan), the module that changes offers a hook that `app` connects at start ([ADR 0006](adr/0006-hooks-for-shared-transactions.md)). Modules never import each other in a circle.

Cross-cutting concerns:

- **Transactions**: one unit of work per use case; follow-up jobs are queued in the same transaction (see above).
- **Background jobs**: a small job queue in SQLite with one worker. Cover downloads after an item is added run first; the owner's slow "Fetch missing covers" and "Re-check" runs and import lookups have background priority and wait their turn. A panic in a job fails that attempt instead of stopping the server, and a job is given up after 5 attempts. Jobs are idempotent and retried with back-off. The owner's runs share one life cycle (`jobs.Runs`: one run at a time; pause, resume and cancel; a generation number so that only one chain of steps goes on; a lost chain is restarted). Text recognition runs inside the request; the daily copy for Hyper Backup and the refresh of cached covers run in a 10-minute housekeeping loop.
- **Configuration**: command-line flags and environment variables set by the package scripts (shared folder, package `var` folder, listener addresses), and settings in the database (edited in the web UI). Source keys and tokens are stored encrypted with a key file in the package's `var` folder, readable only by the package user.
- **Logging**: structured JSON logs (`log/slog`) to `synlibrisd.log` in the package's `var` folder, kept small (one older copy of at most 1 MB); no personal data (contacts, emails) in logs. Writes that may fail without harm (a cache entry, a counter) are logged as warnings instead of being ignored.
- **Health**: `GET /api/v1/health` (database, disk space, last checked copy, job queue, source status, warnings), shown in the web UI and by `synlibrisd health`. Details only for the owner or the home network.

## Text recognition pipeline (recognition module)

**Decision: text recognition runs on the NAS. The phone stays a thin client.** The phone only takes the photo, uploads it, and shows the result. The one exception is live barcode decoding (see below).

*NAS (does the work)*

1. **Barcode**: gozxing (a pure-Go port of ZXing) looks for EAN-13/8 and UPC-A/E on the whole photo with two binarizers, then on enlarged, overlapping tiles, each also turned by 90°, because a phone photo of a back cover often has a small, slightly blurred or tilted barcode.
2. **Text recognition**: PaddleOCR PP-OCRv5 mobile models (text detection + Latin recognition) run by a small **pure-Go interpreter** inside the server ([ADR 0004](adr/0004-pure-go-ocr-runtime.md)): no cgo, no system libraries, no telemetry. The models are loaded on the first photo and unloaded after 10 minutes idle. Photos can be straightened (page corners found and the perspective corrected) and their colour and lighting improved before they are stored as covers.
3. **ISBN extraction**: a tolerant pattern finds an optional `ISBN`, `ISBN-10`, `ISBN-13` or `ISBN:` label followed by 10 or 13 digits (the last may be `X`), separated by hyphens, spaces, dots, commas, colons or nothing. Typical OCR confusions are fixed (`O`→0, `I`/`l`/`|`→1, `S`→5, `B`→8, `Z`→2). A candidate is kept **only if its check digit is valid**. The same is done for ISSN.
4. **Lookup**: valid ISBNs go straight into the normal lookup chain ([Metadata and cover sources](09-metadata-and-cover-sources.md)), so for the user it works the same as scanning a barcode.
5. **Cover text**: when the photo has no code, the request carries no mode either: the text lines with their position and height are ordered for a title search. The largest lettering is the title (consecutive lines joined); a personal name at the start or end of it, or the line that looks most like a name, is the author; lines without letters are dropped. The app then searches the catalogues by title and author. When the barcode was scanned before the photo, its GS1 prefix names the country (and with it the home catalogues and language to try first) and, for music and films, a survey of that prefix at Discogs says whether it is more likely a record or a film. Results are always candidates for the user to accept, never an automatic add.
6. The photos are kept with the item as its cover.

*Alternatives considered*

| Option | Why not chosen |
|---|---|
| ML Kit Text Recognition on the phone | Tested: no more accurate than PaddleOCR on real photos, only faster. It is closed source (Google API terms, no reverse-engineering), sends usage statistics to Google that cannot be switched off, can download model updates by itself, and adds about 4 MB per CPU type to the app. Rejected: it breaks both the thin-client and the cloud-free goals. |
| Fully thin phone: barcodes decoded on the NAS too (pure-Go ZXing port) | The NAS does read barcodes on uploaded photos, as a fallback. For every scan it would need a photo upload and a round trip of about 1 s, which makes shelf scanning noticeably slower than live decoding on the phone. |
| PaddleOCR in Python on the NAS | Needs a Python ML stack of hundreds of MB. The pure-Go engine runs the same models without it. |
| ONNX Runtime or Tesseract on the NAS | C++ builds per architecture, cgo, and telemetry in official ONNX Runtime builds; see [ADR 0004](adr/0004-pure-go-ocr-runtime.md). |
| Synology's own OCR (Synology Photos, Office) | Has no API that packages can call. |

## Lookup pipeline (lookup module)

The provider chain, merge rules, caching and rate limits are described with the sources in [Metadata and cover sources](09-metadata-and-cover-sources.md) (section "Lookup strategy"), and cover handling in the same chapter (section "Cover images").

## Android app components

**Stack**: Kotlin, Jetpack Compose (Material 3), CameraX with **zxing-cpp** barcode decoding (Apache 2.0, fully offline, sends no data anywhere; text recognition runs on the NAS), no local database or background sync, OkHttp with kotlinx.serialization for the API, no dependency-injection framework. Minimum Android 8.0 (API 26).

- **Architecture**: one activity, Jetpack Compose, unidirectional data flow. One `AppModel` (kept in a `ViewModel`) holds the screen stack and the state the screens show; screens send the user's actions to it and it calls the API. The screen stack and typed text survive rotation and the app being stopped in the background (saved state). There is no business logic on the phone: search, lookups, recognition and due dates happen on the NAS.
- **Packages**: one Gradle module `app`, with `data/` (API client and models, pairing, connection route, pinned HTTPS client, stored pairing, cover cache, photo handling) and `ui/` (screens, one file per area: library, item, scanning and results, loans, wishlist, shared lists, places, settings).
- **Versions**: `minSdk 26` (Android 8.0), `targetSdk 37`. Versions of every library in `gradle/libs.versions.toml`. No Google Play services or Google SDKs, so the app also runs on phones without Google services and could be published on F-Droid.
- **API contract**: the client is written by hand; a unit test reads `api/openapi.yaml` and checks that every field the app reads exists there with the same type, and the server's own test checks its answers against the same file.
- **Online only**: no Room database, no WorkManager, no offline queue; see [C4 level 2](11-c4-l2-containers.md), section "Phone–NAS connection".
- **No sharing with other apps**: no share sheet, no `ACTION_SEND`/`ACTION_VIEW` intents to other apps (no SMS, email, dialler, calendar or browser hand-off), no clipboard writes except the explicit **Copy** buttons on prepared reminder texts and wishlist links, no `FileProvider` or content provider, and all components except the launcher activity are `exported=false`.
- **Language**: English only, whatever the phone's language; texts stay in resource files. Catalogue data is shown in its own language.
- **Images**: covers loaded through the same pinned HTTPS client; thumbnails come from the NAS, full covers only when opened.
- **Distribution**: APK signed with the project's release key on GitHub releases; F-Droid later; Google Play optional ([Deployment](14-deployment-dsm-and-android.md)).

---
[Index](README.md) · [← C4 level 2: containers](11-c4-l2-containers.md) · [C4 level 4: data model, storage, search and API →](13-c4-l4-code-data-model-and-api.md)
