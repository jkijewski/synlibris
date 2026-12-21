# SynLibris design

Version 1.5, 18 December 2026 (initial design 1.0 of 5 December, git tag `design-1.0`)
Status: approved. What to build is specified in [specs](../specs/README.md), which take precedence where they differ. Architecture decisions taken later are recorded as ADRs in [adr/](adr/), and the chapters are kept up to date with them: dropped options are removed from the text (git history and the ADRs keep them).

SynLibris is a private home library catalogue for books, CDs, vinyl, cassettes and films on physical media (games later). The catalogue lives on a Synology NAS as a native DSM package; a thin Android app scans barcodes or photographs ISBNs and title pages, and adds, browses and lends items. Nothing is tracked.

## How this document is organised

From top to bottom: **business** (why and for whom), **functions** (what it does), **data sources**, then **architecture in the C4 model** (context → containers → components → code), then deployment, security, quality and delivery.

## Chapters

**Part I: Business**

- [Vision, goals and users](01-vision-and-goals.md)
- [Review of existing apps](02-market-review.md)
- [Feature overview](03-feature-overview.md)

**Part II: Functions**

- [Adding items: scanning, photos, no-barcode items](04-adding-items.md)
- [Library, search, statuses and reports](05-library-search-and-reports.md)
- [Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md)
- [Family members and activity](07-family-and-activity.md)
- [Import, export, backup and restore](08-import-export-backup.md)

**Part III: Data sources**

- [Metadata and cover sources](09-metadata-and-cover-sources.md)

**Part IV: Architecture (C4)**

- [C4 level 1: system context](10-c4-l1-system-context.md)
- [C4 level 2: containers](11-c4-l2-containers.md)
- [C4 level 3: components](12-c4-l3-components.md)
- [C4 level 4: data model, storage, search and API](13-c4-l4-code-data-model-and-api.md)

**Part V: Deployment and cross-cutting concerns**

- [Deployment: DSM package and Android app](14-deployment-dsm-and-android.md)
- [Security and privacy](15-security-and-privacy.md)
- [Quality: testing, speed, accessibility and CI](16-quality-testing-and-ci.md)

**Part VI: Delivery**

- [Repository layout and delivery plan](17-repository-and-delivery-plan.md)
- [Open questions](18-open-questions.md)

**Appendix**

- [Appendix: test results](19-appendix-test-results.md)
- [Sources](20-sources.md)

## Key decisions at a glance

| Topic | Decision | Chapter |
|---|---|---|
| Privacy | No tracking by Microsoft, Google or anyone else; only catalogue lookups leave the home | [15](15-security-and-privacy.md) |
| Phone app | Thin, online-only Kotlin client, English only (local address at home, owner-set remote address and port only away, both carried by the pairing QR), shares nothing with other apps, ZXing barcodes, no Google SDKs, only camera and internet permissions | [4](04-adding-items.md), [12](12-c4-l3-components.md) |
| Metadata | National catalogues first (Biblioteka Narodowa, e-ISBN, DNB, BnF and more), then Open Library, Google Books, MusicBrainz, Discogs, TMDB; the owner can change the order | [9](09-metadata-and-cover-sources.md) |
| Lending | Lend out and borrow in, friends entered by hand, reminders inside the app; private wishlists; shared lists for friends through a time-limited QR code or link | [6](06-lending-borrowing-wishlist.md) |
| Backend | Native DSM 7.2+ package (SPK), one Go binary, unprivileged package user | [11](11-c4-l2-containers.md), [14](14-deployment-dsm-and-android.md) |
| Architecture | Modular monolith: one Go package per module, each owning its tables ([ADR 0005](adr/0005-module-table-ownership.md)), hooks for changes that span modules ([ADR 0006](adr/0006-hooks-for-shared-transactions.md)), jobs queued in the same transaction | [12](12-c4-l3-components.md) |
| Storage and search | SQLite + FTS5; typo-tolerant search tested on 6,727 real records | [13](13-c4-l4-code-data-model-and-api.md) |
| Text recognition | On the NAS: PaddleOCR models in SynLibris's own pure-Go engine ([ADR 0004](adr/0004-pure-go-ocr-runtime.md)); tested against ML Kit on real photos | [12](12-c4-l3-components.md), [19](19-appendix-test-results.md) |
| Backup | Hyper Backup keeps the versions; SynLibris makes one checked database copy a day for it and restores by a dropped file | [8](08-import-export-backup.md) |

## Version history

- v1.5, 18 December 2026: pre-release review: the C4 chapters (10–13) checked against the code and corrected: three listeners and reverse-proxy ports in the container diagram, home and remote address, owner password reset by file, module list with reports, idempotency and archtest, the recognition pipeline as built, the Android structure, real table names and the API grouped as in `api/openapi.yaml`; ADR 0006 (hooks for changes that span modules); personal names replaced by roles.
- v1.4, 15 December 2026: wishlist built from the maintainer's answers: each person's own, private list of specific items (scan or catalogue search, no free-text wishes), shared whole as a QR code or a copied link for 1, 7, 30 or 60 days with the ISBN/EAN and a "Where to buy" search; adding an item closes only the adder's own entry, others see "Now in the library"; reservations and gift texts (email, PDF) dropped from this version.
- v1.3, 9 December 2026: shared lists built ("implement sharing a list of books as described in design"): library lists from the phone, the QR picture made on the NAS, the evening ending at the phone's midnight, saved defaults per person, a page that adapts from phones to desktops, the share port set up as a DSM reverse-proxy rule by the owner. Wishlist lists follow with the wishlist. 10 December: the page got a "search in anything, title or author" switch and highlights the searched words.
- v1.2, 9 December 2026: chapters brought in line with the code and later decisions ("clean up dropped decisions"): pure-Go OCR instead of ONNX Runtime and Tesseract (ADR 0004), English only, Svelte web UI on the home network through the 443 alias, three local listeners (ADR 0003), gozxing on the NAS, the Android stack and backend package layout as built.
- v1.1, 8 December 2026: covers are never shipped; every installation fetches its own. Cover licence notes per cover on the Details page; owner's slow "Fetch missing covers" run in the web UI; Open Library cover limit corrected (100 per 5 minutes); DNB/MVB removed as a cover source (libraries only); Google Books and Discogs covers kept only as a refreshed cache; Discogs covers left out of shared lists. Specs (LKP-130) aligned 8 December.
- v1.0, 5 December 2026: v0.38 approved by the maintainer as the initial design; initial specification 0.1 written from it in `specs/`; shared-list URL and repository layout aligned with the specs.
- v0.38, 5 December 2026: member rights confirmed; speed targets with spinners and progress meters; accessibility basics for v1. No open questions left.
- v0.37, 5 December 2026: review answers: dedicated HTTPS port for the app, owner password reset by a DSM admin, guest view defined, optional locations, Polish and English, box sets and series, optional value and condition fields, API version check with update prompt, guest data deletion.
- v0.36, 5 December 2026: design review. Fixed inconsistencies (friends' contacts no longer open other apps, wishlist stored per person rather than as a copy status, scan-screen purpose switch for lend/borrow/wishlist, TMDB added to the outbound list and diagrams, API and data model completed for wishlist, settings, sources and import review, stale references); 12 undefined areas added to the open questions with recommendations.
- v0.35, 5 December 2026: one photo button; the NAS recognises whether it shows a barcode, a printed ISBN or a cover/title page; cover matches always need the user's acceptance.
- v0.34, 5 December 2026: import restores missing diacritics and national letters (any language, guided by the book's language) from the catalogue spelling.
- v0.33, 5 December 2026: imported ISBN, titles and authors are verified against the catalogues; differences go to a review list where the owner keeps the imported or the catalogue value.
- v0.32, 5 December 2026: My Library CSV import specified against the owner's real export (column mapping, ISBN and text clean-up); import enrichment and cover searches run asynchronously within rate limits.
- v0.31, 5 December 2026: open questions answered: DS220+ (x86_64 first), owner-set address and port carried by the pairing QR, films on physical media in v1, green field, publication under MIT.
- v0.30, 5 December 2026: phones pair with an account by QR code only; owner unpairs phones in the web UI.
- v0.29, 5 December 2026: sources stay within free limits (daily budgets); one owner account per keyed source, set up in the web UI with a connection test.
- v0.28, 4 December 2026: adding an item to the library removes it from the wishlist, controlled by one family-wide setting (remove, ask, keep).
- v0.27, 3 December 2026: shared-list address set in the app (router's public address + share port); no network diagnostics.
- v0.26, 3 December 2026: shared lists use one dedicated HTTPS port on the NAS; router and network setup are out of scope.
- v0.25, 3 December 2026: shared lists outside home through one dedicated forwarded port; anonymous visitors vs named guests (lending requests in the next version); "Never expose" flag for private items.
- v0.24, 3 December 2026: shared lists: library or wishlist shown to friends through a time-limited QR link, read-only, at home or (optionally) from the internet.
- v0.23, 3 December 2026: order of ways to add an item, with manual entry as the last resort.
- v0.22, 3 December 2026: My Library exports CSV as well as XLSX; JSON export and import specified as the open, documented format of the library.
- v0.21, 3 December 2026: chapter 01 opens with what SynLibris is for (an inventory of a home library).
- v0.20, 3 December 2026: web UI for the owner only, family members and guests use the app; Copy button for prepared reminder and gift texts.
- v0.19, 3 December 2026: phone app is online only (home network or VPN, no offline copy or sync) and shares nothing with other apps or services.
- v0.18, 3 December 2026: routing of book lookups by ISBN registration group (country or language area).
- v0.17, 3 December 2026: reorganised top-down (business, functions, sources, C4 architecture, deployment and cross-cutting, delivery); C4 context and container diagrams added.
- v0.16: split into chapter files. v0.15: privacy principle clarified (no tracking; catalogue traffic is fine).
- v0.1–v0.14, 2–3 December 2026: chapters built up step by step.

Older versions of the design are in the git history.
