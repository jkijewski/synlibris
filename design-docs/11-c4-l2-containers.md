*SynLibris design · Part IV: Architecture (C4)*

# C4 level 2: containers

## Container diagram

```mermaid
C4Container
  title SynLibris: containers
  Person(owner, "Owner", "Administers")
  Person(user, "Family member", "App only")
  Person_Ext(friend, "Friend", "No account")
  System_Boundary(phone, "Android phone") {
    Container(app, "SynLibris app", "Kotlin, Jetpack Compose", "Online thin client: live barcode reading (zxing-cpp), photos, browsing, lending, wishlist; no local database, no sharing with other apps")
  }
  System_Boundary(nas, "Synology NAS, DSM 7.2+") {
    Container(proxy, "DSM web server", "nginx: Web Station alias and reverse-proxy rules", "TLS with the DSM certificate; /synlibris on 443, the app port (e.g. 9443), the shared-list port (e.g. 9444)")
    Container(api, "synlibrisd", "Go, one binary, three local listeners (ADR 0003)", "REST API, business logic, lookups, text recognition, search, jobs, backups")
    Container(web, "Web UI", "Svelte single-page app embedded in synlibrisd", "Owner only, home network only: library, imports, exports, reports, settings")
    Container(sharepage, "Shared list page", "Plain HTML, one JS file and one JSON request, embedded in synlibrisd", "Read-only, time-limited library list or wishlist for friends")
    ContainerDb(db, "Library database", "SQLite (WAL, FTS5), pure-Go driver", "Catalogue, loans, users, history, job queue")
    Container(files, "Shared folder synlibris", "DSM shared folder", "Database, covers, daily checked copy for Hyper Backup")
  }
  System_Ext(cat, "Catalogues", "National libraries, Open Library, Google Books, MusicBrainz, Discogs, TMDB …")
  Rel(user, app, "Uses")
  Rel(owner, app, "Uses")
  Rel(owner, web, "Administers", "browser, home network")
  Rel(friend, sharepage, "Opens via QR code or link", "browser")
  Rel(app, proxy, "REST/JSON", "HTTPS, pinned certificate")
  Rel(proxy, api, "Forwards", "HTTP to 127.0.0.1:8787 / 8789 / 8788")
  Rel(api, db, "SQL")
  Rel(api, files, "Reads, writes")
  Rel(api, cat, "Lookups", "HTTPS, allow-list, rate limits")
```

```
 ┌──────────────────────────┐  HTTPS, pinned certificate
 │ Android app (Kotlin)     │  home address at home, remote address away
 │  • CameraX + zxing-cpp   │ ───────────────────────────────────────────────┐
 │  • online only, no local │                                                │
 │    database              │                                                ▼
 └──────────────────────────┘        ┌───────────────────────────────────────────────────┐
                                     │ Synology NAS, DSM 7.2+                            │
 ┌──────────────────────────┐ :443   │  DSM nginx (TLS)                                  │
 │ Browser (owner, at home) │ ──────▶│   /synlibris alias  ──▶ 127.0.0.1:8789 web UI     │
 └──────────────────────────┘        │   app port (9443)   ──▶ 127.0.0.1:8787 app API    │
 ┌──────────────────────────┐ :9444  │   share port (9444) ──▶ 127.0.0.1:8788 /s/… only  │
 │ Friend's browser         │ ──────▶│                │                                  │
 └──────────────────────────┘        │  synlibrisd (one Go binary, user synlibris)       │
                                     │   ├ REST API /api/v1/… (api/openapi.yaml)         │
                                     │   ├ embedded web UI and shared-list page          │
                                     │   ├ lookups: routing, merge, cache, rate limits   │
                                     │   ├ text recognition: pure-Go engine + PaddleOCR  │
                                     │   ├ job queue, daily checked copy                 │
                                     │   └ SQLite (WAL, FTS5)                            │
                                     │                │                                  │
                                     │  shared folder synlibris/                         │
                                     │   ├ synlibris.db                                  │
                                     │   ├ covers/ab/cd/<id>.jpg                         │
                                     │   └ backups/synlibris-hyperbackup.db (+ .json)    │
                                     └───────────────────────────────────────────────────┘
                                                      │ outbound HTTPS
                                                      ▼
          national library catalogues · Open Library · Google Books · MusicBrainz · Discogs · TMDB
```

## Containers

| Container | Technology | Responsibility | Runs where |
|---|---|---|---|
| Android app | Kotlin, Compose, CameraX, zxing-cpp | Scan, photograph, browse, lend, wishlist, shared lists; online only, nothing stored but the pairing (encrypted with an Android Keystore key) and a small cover cache | Family phones |
| DSM web server | nginx, configured by the package (Web Station `webservice` resource for the `/synlibris` alias) and by the owner (two reverse-proxy rules) | TLS with the DSM certificate; forwards to the three local listeners | NAS |
| synlibrisd | Go, one binary, no cgo | REST API, business logic, lookups, text recognition, search, jobs, backups; listens only on 127.0.0.1 ([ADR 0003](adr/0003-three-local-listeners.md)) | NAS, as package user `synlibris` |
| Web UI | Svelte SPA embedded in the binary | Desktop UI for the owner only; answers only clients on the home network | Served by synlibrisd, runs in the owner's browser |
| Shared list page | One HTML page, a small plain JS file and a stylesheet embedded in the binary; data as one JSON request | Read-only, searchable list for friends with a valid share token; served on its own listener so it can be exposed without exposing anything else | Served by synlibrisd, runs in the friend's browser |
| Library database | SQLite file | All structured data, search indexes, job queue | NAS shared folder |
| Shared folder | DSM shared folder `synlibris` | Database, covers, checked copies for Hyper Backup | NAS |

Text recognition is not a separate container: the PaddleOCR PP-OCRv5 models run inside synlibrisd in SynLibris's own pure-Go interpreter ([ADR 0004](adr/0004-pure-go-ocr-runtime.md)).

## Why a native package and not Docker

- Container Manager is only available on some (mostly x86 "plus") models. A native package also runs on value and ARM models (J/j and many "play" units); the armv8 build is experimental until it has been tried on ARM hardware.
- One package of about 20 MB (the binary plus the text recognition models) with no runtime to install. Memory use stays in tens of MB, and rises to about 180 MB for a few minutes after a cover photo while the models are loaded, which matters on 1–2 GB NAS models.
- It integrates with DSM: Package Center install and upgrade, the DSM main-menu icon, a shared folder that Hyper Backup picks up, the log in the package's own `var` folder.
- Docker would make sense only if the backend needed a heavy runtime (for example Python ML or a separate database server). This design avoids both. A Dockerfile can still be offered for people who prefer it, built from the same binary.

## Backend technology choice

| Option | For | Against |
|---|---|---|
| **Go + SQLite (pure-Go driver, no cgo)** (chosen) | Cross-compiles to `x86_64` and `aarch64` (the experimental armv8 package) from any Linux PC with `GOOS/GOARCH`; single binary; static web UI embedded with `go:embed`; good HTTP and concurrency libraries | Need care with SQLite FTS5 in the chosen driver (modernc.org/sqlite supports it) |
| Python (FastAPI) | Fast to write | Depends on the DSM Python package version, or bundling an interpreter per architecture; slower on ARM |
| Node.js | Same language as a web UI | Must depend on Synology's Node package or bundle Node per architecture |
| Kotlin/JVM (share code with Android) | Code sharing | JVM memory footprint is too heavy for small NAS models |

Database: **SQLite** in WAL mode with FTS5; see [C4 level 4: data model, storage, search and API](13-c4-l4-code-data-model-and-api.md) for the storage and search design and its test.

## Authentication and access

- **Accounts**: SynLibris keeps its own small user table with roles Owner and Member ([Family members and activity](07-family-and-activity.md)). The install wizard sets the owner's password; the owner adds family members in the web UI, and each pairs their phone with their own QR code.
- **Phone pairing (QR code only)**: every phone, the owner's included, is paired with an account by scanning a QR code; there is no typed URL, code or password on the phone. The owner opens **Users and devices** in the web UI, picks the account and taps **Pair a phone**. The QR code holds the home address and port, the optional remote address and port, the shared-list port (all from Settings → Connection), the SHA-256 fingerprint of the NAS certificate and a one-time pairing code that is valid for 10 minutes and works once. The phone exchanges the code for a long-lived device token, stored encrypted with a key kept in the Android Keystore. One account can have several phones.
- **Breaking a pairing**: in **Users and devices** the owner sees every paired phone (account, phone name, paired on, last used) and can **Unpair** any of them. It takes effect at once: the token is deleted on the NAS, the phone's next request is refused, and the app then deletes its pairing and cover cache and returns to the pairing screen. A member can also unpair their own phone in the app's settings. Removing an account unpairs all its phones.
- **Web UI**: owner only, home network only; session cookie after password login (Argon2id), with a lock-out after 5 failed attempts in 15 minutes. Member accounts have no password at all: they exist only through their paired devices, so there is nothing to guess.
- **Forgotten owner password**: a DSM administrator puts a `reset-owner-password.txt` file with the new password into the shared folder and restarts the package (being able to write there is the proof of owning the NAS). The file is read and deleted at start.
- **Addresses and ports**: the owner sets in Settings → Connection a **home address** (for example `192.168.1.10`) and the **app port**, optionally a **remote address** (public IP or DDNS name) and port, and the port for shared lists. The app port is **dedicated to SynLibris**: a DSM reverse-proxy rule on it forwards only to the app API, so remote use never exposes DSM's own web port or login ([Deployment](14-deployment-dsm-and-android.md)). These go into every pairing QR code. How the remote address is reached (router, DNS) is the owner's network, outside SynLibris.
- All passwords hashed with Argon2id; all traffic, at home too, over HTTPS.

## Phone–NAS connection

The phone app is **online only**: the phone always reaches the NAS over the network, so an offline copy, a change queue and sync conflict handling are not worth their complexity.

- The NAS is the only copy of the data. Every screen reads it through the REST API; every change is a direct API call that succeeds or shows an error.
- **Home first**: the app uses the home address whenever it answers, and the remote address only when it does not (away from home); it checks again when the app comes back to the foreground and every 30 seconds in the background while it is open. Both must show the pinned certificate. It never tries relays or tunnels.
- **No connection**: a clear "NAS not reachable" screen with a retry button. Nothing is queued on the phone.
- **API version**: the NAS exposes its API version (`GET /api/v1/version`), separately from the package version; it changes only when the interface changes, and a minor step only adds. The app knows the oldest API version it needs; if the NAS is older it shows "Please update SynLibris on the NAS", and if the NAS needs a newer app it shows "Please update the app", instead of failing in odd ways.
- **Safe retries**: each create request carries an `Idempotency-Key` header, so a request repeated after a dropped connection doesn't add the item twice.
- **Freshness**: lists reload when a screen opens and on pull-to-refresh. Two people editing the same item at once is handled with `If-Match` (an ETag per item): the second save is refused and can reload or overwrite; the overwritten values stay in the history so the web UI can restore them.
- **Covers**: thumbnails are kept in a small, size-capped image cache in the app's private storage (just for speed), cleared on unpairing.
- **Due-soon and overdue loans** are computed on the NAS and shown when the app opens. There are no background jobs on the phone.

---
[Index](README.md) · [← C4 level 1: system context](10-c4-l1-system-context.md) · [C4 level 3: components →](12-c4-l3-components.md)
