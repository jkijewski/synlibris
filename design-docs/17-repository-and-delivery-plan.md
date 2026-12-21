*SynLibris design · Part VI: Delivery*

# Repository layout and delivery plan

## Repository layout

```
repository/
├── backend/            Go module: cmd/synlibrisd, internal/<modules> (see [C4 level 3: components](12-c4-l3-components.md))
├── web/                web UI source (built into backend/internal/web/dist)
├── android/            Gradle project, one app module, versions in gradle/libs.versions.toml
├── spk/                INFO template, conf/, scripts/, ui/, wizard, icons, build.sh
├── ocr/                fetch-models.sh (pinned, checksummed PaddleOCR models; not in git)
├── scripts/            check.sh (all checks), privacy checks, tool versions
├── api/openapi.yaml    API contract
├── design-docs/        this design (initial design 1.0), adr/ for later decisions
├── specs/              requirements: spec format guidelines, one spec per area, backlog
├── docs/               user/ (user documentation), development/ (releases), images/
├── VERSION             the release version, for the package and the app
└── CHANGELOG.md, SECURITY.md, CONTRIBUTING.md, THIRD_PARTY_LICENSES.md, LICENSE
```

## Delivery plan

| Milestone | Scope | Result |
|---|---|---|
| **M0 Spike** (1 week) | Provider endpoints are already tested ([Metadata and cover sources](09-metadata-and-cover-sources.md)); remaining: a larger and harder OCR photo set (first 5 real photos done, [C4 level 3: components](12-c4-l3-components.md)) and OCR timing on the DS220+ (not a blocker), and a "hello world" SPK that runs as `package` and is reachable through the reverse-proxy portal on the user's NAS | Confirms the assumptions marked "verify" in this document |
| **M1 Backend MVP** | SQLite schema, items/copies/locations CRUD, lookup chain for books (BN, e-ISBN incl. PDF cover extraction, Open Library, DNB, BnF, Google Books) with caching, FTS search, pairing and tokens, SPK for x86_64 (DS220+) | Usable from curl and the minimal web UI |
| **M2 Android MVP** | Pairing, single scan and add, library list with search, item detail, connection to the owner-set address from the pairing QR | Daily use for books |
| **M3 Music** | Discogs + MusicBrainz + Cover Art Archive + DNB/BnF by EAN + BN by catalogue number, tracklists, music-specific fields | CDs and vinyl |
| **M3b Films** | VHS, VCD, DVD, Blu-ray: BN/DNB/BnF by EAN, TMDB details (owner's key), cover-photo flow for VHS/VCD, film fields | Films on physical media |
| **M4 Comfort** | Places, series, value and condition, box sets, lending and borrowing with reminders, wishlist, shared lists (QR links), import wizard (My Library CSV/XLSX, Libib, Goodreads, generic CSV), exports, backups and restore, statistics | Feature parity with My Library plus lending and shared lists |
| **M5 Polish** | Pre-release review: tests, lint, release signing, armv8 build (experimental), user documentation, README, changelog, security policy; later: web UI bulk edit, DSM login, armv7 | Ready to publish (1.0.0) |

## Licence and publication

Decided on 5 December 2026: SynLibris will be **published**, under the **MIT licence** (backend, Android app, web UI and documentation).

- **Dependencies** stay MIT-compatible: Go standard library, modernc.org/sqlite (BSD-3), gonum (BSD-3), gozxing (MIT), PaddleOCR models (Apache 2.0), zxing-cpp on the phone (Apache 2.0), OkHttp (Apache 2.0), Svelte and Bootstrap (MIT), Jetpack/AndroidX and Kotlin (Apache 2.0). Apache 2.0 parts keep their own `NOTICE`; `THIRD_PARTY_LICENSES.md` lists all of them. Anything GPL is avoided.
- **Data sources**: every installation uses its own owner's accounts and keys (Discogs, Google Books, TMDB), so the project itself holds no keys and accepts no provider terms on behalf of users. Required attributions (Discogs, TMDB, Open Library) are shown in the app and web UI.
- **Channels**: SPK on GitHub releases (later SynoCommunity, if accepted), Android app on GitHub releases, later F-Droid (possible because there are no Google or other proprietary SDKs); Google Play optional.
- **Repository**: public from the first commit; releases follow the [release guide](../docs/development/release.md).
- **Starting point**: green field. The owner's My Library CSV export (5 December 2026) is the importer's real-data test case (kept outside the repository); a My Library backup with covers may follow.

---
[Index](README.md) · [← Quality: testing and CI](16-quality-testing-and-ci.md) · [Open questions →](18-open-questions.md)
