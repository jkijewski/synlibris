<p align="center"><img src="docs/images/banner.png" alt="SynLibris: your family's books, music and films, catalogued on your own Synology NAS" width="100%"></p>

# SynLibris

**Your family's books, CDs, vinyl, cassettes and films, catalogued on your own Synology NAS.** Scan a barcode with the phone and SynLibris looks it up in national library catalogues, fetches the cover and puts it on the shelf. You can see who borrowed what, which volume of a series is still missing, and whether you already own the book you're holding in a bookshop. Everything stays at home: no account, no cloud, no tracking.

<p align="center"><img src="docs/images/phone-screens.png" alt="The Android app: library, item, loans and wishlist" width="100%"></p>

## Why SynLibris

- **It's yours.** The catalogue lives in one SQLite database on your NAS and is backed up by Hyper Backup like the rest of your files. Covers and cover photos stay on the NAS. Nothing phones home.
- **The whole family can use it.** One owner looks after it in the browser. Everyone else pairs their Android phone once with a QR code and can add, find, lend and return.
- **Proper catalogue data.** Look-ups go to national libraries first (Biblioteka Narodowa, e-ISBN, DNB, BnF, Library of Congress, BNE, Libris and more), then Open Library, Google Books, MusicBrainz, Discogs and TMDB. You choose the order.
- **No barcode? Photograph the cover.** The NAS reads the text on the cover itself, with PaddleOCR models run by SynLibris's own pure-Go engine. The photo never leaves your home.
- **More than books.** CDs, vinyl, cassettes, DVD, Blu-ray, VHS and VCD, with several copies per title, box sets, series and locations.

## A look around

The owner's web UI opens from the DSM main menu and works on the home network only.

<p align="center"><img src="docs/images/web-library.png" alt="The library as a wall of covers" width="100%"></p>

| | |
|---|---|
| ![An item with its copies, loans and catalogue data](docs/images/web-item.png) | ![Search that forgives missing accents and typos](docs/images/web-search.png) |
| **Every item, every copy:** where it stands, who has it, what it's worth, and where each fact came from. | **Search that forgives:** "glas rod" finds *The Glass Road*. |
| ![Loans and borrowed items with due dates](docs/images/web-loans.png) | ![A series with the missing volume greyed out](docs/images/web-series.png) |
| **Lending:** friends, due dates and overdue reminders inside the apps. | **Series:** see at a glance which volume is missing. |

<p align="center"><img src="docs/images/web-reports.png" alt="Report of the library by genre" width="100%"></p>

**Reports** count the library by genre, year, language, media and location, list loans and missing data, and export to CSV or XLSX or print. Click any number to open those items.

## What it does

- **Adding:** scan ISBN, EAN or UPC barcodes, photograph a cover, search by title or type it in. Catalogue numbers work for records and CDs.
- **Covers:** from the catalogues, with their licence recorded, or your own photo, straightened and colour-corrected on the NAS.
- **Lending and borrowing:** lend to friends, record what you borrowed, extend and return from any phone.
- **Wishlists:** each person keeps a private one and can share it with a link or QR code that expires.
- **Shared lists:** show part of the library to a friend on a read-only page that expires.
- **Import and export:** CSV, XLSX, My Library, Libib, Goodreads, The StoryGraph and Lubimyczytać, plus a full JSON archive.
- **Upkeep:** re-check items against the catalogues, fetch missing or small covers, and undo any change from the history.
- **Backups the Synology way:** a daily, checked copy of the database for Hyper Backup to keep. To restore, drop in a file.

## Requirements

- A Synology NAS with **DSM 7.2** or newer and an **x86_64** (Intel or AMD) processor, such as the DS220+, DS920+ or DS1522+. An **armv8** (64-bit ARM) package is built too, but it is **experimental and completely untested**: the maintainer has no ARM Synology, so it has never run on ARM hardware. Reports are welcome.
- **Web Station**, which Package Center installs for you if it's missing.
- **Android 8.0** or newer for the app. There is no iPhone app.
- Optional: free API keys for Discogs, TMDB and a few cover sources. Everything else works without keys.

## Getting started

1. Download the `.spk` for your NAS and the `.apk` from the [releases page](https://github.com/jkijewski/synlibris/releases).
2. In DSM open **Package Center → Manual Install**, pick the `.spk` and choose the owner's name and password.
3. Give the phone app its own port with a DSM reverse proxy rule, then add the family in **Users and devices** and pair each phone with its QR code.

The [installation guide](docs/user/install.md) walks through each step, including reaching the NAS from away from home.

## Privacy

- SynLibris talks only to the catalogues and cover sources you turn on, and only to look up what you scanned or searched.
- No analytics, no crash reporting, no Google services, no ads. The app asks for the camera and network permissions and nothing else.
- The web UI answers only on your home network. Phones pin the NAS certificate when they pair.
- More in [Privacy](docs/user/privacy.md) and [SECURITY.md](SECURITY.md).

## Documentation

- [User guide](docs/user/README.md): installing, the phone app, the web UI, lending and wishlists, import and export, catalogues, backups, troubleshooting.
- [Design](design-docs/README.md): business view, C4 architecture, deployment and security, with [architecture decisions](design-docs/adr/).
- [Specification](specs/README.md): numbered, testable requirements and the [backlog](specs/backlog.md).
- [REST API](api/openapi.yaml), checked against the server by a test.
- [Changelog](CHANGELOG.md) and [how releases are made](docs/development/release.md).

## Building from source

| Part | Folder | Build and test |
|---|---|---|
| NAS server `synlibrisd` (Go, SQLite, no CGO) | [`backend/`](backend/) | `go test ./...` |
| Owner web UI (Svelte), embedded in the server | [`web/`](web/) | `npm ci && npm run build && npm test` |
| Android app (Kotlin, Jetpack Compose) | [`android/`](android/README.md) | `./gradlew testDebugUnitTest assembleDebug` |
| DSM package | [`spk/`](spk/README.md) | `spk/build.sh x86_64` or `spk/build.sh armv8` |

`scripts/check.sh` runs every check that CI runs. `scripts/screenshots/run.sh` makes the pictures on this page from a made-up demo library. Please read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.

## Licence

[MIT](LICENSE). Third-party components and their licences are listed in [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md); their full notices are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt), which also ships inside the DSM package and the app. Catalogue data and covers keep the terms of their sources, and SynLibris records the source and licence of every cover.

Synology and DSM are trademarks of Synology Inc. SynLibris is an independent project, not affiliated with or endorsed by Synology. Other product and service names belong to their owners.
