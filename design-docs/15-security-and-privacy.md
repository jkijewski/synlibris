*SynLibris design · Part V: Deployment and cross-cutting concerns*

# Security and privacy

## Threat model (short)

The library holds little sensitive data, but it does hold **friends' names, phone numbers and emails**, and the NAS usually holds much more valuable data. The main risks are therefore (1) SynLibris becoming a way into the NAS, (2) leaking contact data, and (3) losing the catalogue. The design goal: **SynLibris must not make the NAS less safe than it was before installing it.**

## Recommendations for the backend (DSM)

| Area | Measure |
|---|---|
| Privileges | Runs as the unprivileged `package` user with access only to its own folders and its shared folder. No root, no shell-outs to system tools. |
| Network exposure | Listens on localhost only, behind DSM's nginx with DSM's TLS certificate. The app is reached only at the address and **its own dedicated HTTPS port** that the owner configures (Settings → Connection), which forwards to the SynLibris API and nothing else; DSM's own ports and login are never needed from outside; how that is exposed is the owner's network decision. Everything on it requires a paired device token or the owner's login, with rate limits and lock-outs, and phones pin the NAS certificate. No third-party relays (QuickConnect, Tailscale). |
| Authentication | Argon2id password hashes; login rate limit and temporary lockout per device, with a higher limit for all devices together; sign-ins started by another website are refused; device tokens (random 256-bit, stored hashed, revocable per device); web sessions in `HttpOnly`, `Secure`, `SameSite=Strict` cookies; CSRF token for state-changing web requests. |
| Authorisation | Every use case checks the role (Owner / Member) in the application layer, not only in the UI. Web UI endpoints and admin functions (users, devices, settings, imports, exports, backups, restore) accept only the owner. |
| Input handling | Strict JSON schemas from OpenAPI; parameterised SQL only; FTS5 queries built from escaped tokens (users cannot inject FTS syntax that breaks the query). |
| Uploads (photos, imports) | Size limits (photos 15 MB, imports 50 MB); image decoding with pixel and memory limits, one picture at a time (protects against "decompression bombs"); limits on the cells and unpacked size of import files; EXIF metadata stripped from stored photos (removes GPS location); archive import checks every path (no `../` "zip slip") and total unpacked size. |
| XML (ONIX from e-ISBN, MARCXML, SRU) | Parsed with Go's `encoding/xml`, which does not resolve external entities, so XXE attacks are not possible; size limits on responses. |
| Outbound requests (SSRF) | The server only calls a fixed allow-list of provider hosts. Cover URLs from providers are checked against that list and must resolve to public addresses, so a crafted URL cannot make the NAS call `http://192.168.1.1/` or DSM itself. |
| Secrets | Provider keys and tokens encrypted at rest (AES-256-GCM; the key file is in the package's own folder, not in the shared folder), never returned by the API (only "set / not set"), never logged. The encryption key also travels in the database, encrypted with a key derived from the owner's password (Argon2id), so backups hold the API keys only in encrypted form and a restore on another NAS unlocks them at the owner's next sign-in (EXP-110). Developers keep test tokens in `.secrets.env` (ignored by git), never in the repository. |
| Web UI | Content Security Policy (no inline scripts, no third-party hosts), `X-Frame-Options: DENY`, no external fonts or analytics. |
| Dependencies | Few, well-known Go modules; `govulncheck` and Dependabot in CI; reproducible builds; SHA-256 checksums for released SPKs. |
| Backups | Backups stay inside the shared folder and inherit DSM's protection; API keys in them stay encrypted (see Secrets). Hyper Backup's own encryption is recommended for off-site copies. A full export (EXP-010) holds friends' contact details and wishlists in plain JSON, and the API keys only when the owner ticks them after a strong warning (EXP-140); it is downloaded only in the owner's web UI. |

## Shared lists (QR links for friends)

Shared lists ([Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md)) are the only part of SynLibris that anonymous people can open, and possibly from the internet. They are designed so that a leaked link or an open port reveals as little as possible:

| Area | Measure |
|---|---|
| Token | 128 random bits in the URL path (base64url), stored only as a hash. Expires at a fixed time (30 days at most), can be revoked at once, and grants read access to **one** filtered list and nothing else. |
| Content | Official publication data and small covers only. Items marked **Never expose** are filtered out on the server and can't be included by any option. Never contact data, loans with names, notes, prices, locations, ratings, reading status or history. The JSON is built from an allow-list of fields, so a new database column cannot leak by accident. |
| Separate listener | The share page is served by its own HTTP listener with its own router that knows only `/s/…` routes. The REST API, web UI and login are not reachable through it, even by mistake. |
| Dedicated port | Off by default. Shared lists use **one HTTPS port used only for them** (for example 9444, chosen by the owner): a DSM reverse proxy rule on that port, created once by the owner like the app's rule, with DSM's certificate, forwards to the share listener and nowhere else. The owner then switches shared lists on in Settings → Connection. SynLibris changes nothing on the router. The app's API, the web UI and DSM's login are never reachable through this port. The share listener is **open only while at least one share is valid**; otherwise the port answers nothing useful. |
| Abuse | Per-IP rate limit (300 requests a minute; after 10 wrong tokens in 10 minutes the address gets nothing for the rest of that time; counters in memory only), no directory listing, `X-Robots-Tag: noindex`, `Referrer-Policy: no-referrer`, strict Content Security Policy, no cookies. Wrong or expired tokens get the same short "not available" page, so tokens can't be probed. |
| Logging | Only the open counter and the last-opened time per share. No IP addresses or browser data are stored. |
| Phone | The app shows the QR code. A library link can't be copied or shared. A wishlist link has **Copy link** (decided 15 December 2026), the same user-tapped clipboard write as the loan texts; no other app is opened. A copied wishlist link can travel further than intended, so it shows only the allow-listed wish fields, expires (60 days at most) and can be stopped at once. |

## Recommendations for the Android app

| Area | Measure |
|---|---|
| Permissions | Only `CAMERA` and `INTERNET` (see below). |
| Transport | HTTPS only (`usesCleartextTraffic=false`). Pairing by QR includes the **SHA-256 fingerprint of the NAS certificate**, and the app pins it, so a self-signed DSM certificate on the LAN works securely without "trust all" shortcuts. A certificate renewal (for example Let's Encrypt) is accepted when signed by a public CA for the same name, or by re-pairing. |
| Token storage | Device token in EncryptedSharedPreferences / DataStore backed by the Android Keystore. |
| Local data | No local database: the phone keeps only the device token and a small cover-thumbnail cache in the app's private storage, both deleted on unpairing. Android backup and device-to-device transfer are disabled (`allowBackup=false` and empty `dataExtractionRules`), so nothing is copied to Google Drive or another phone. The NAS is the backup. |
| No sharing | The app shares nothing with other apps or services: no share sheet, no intents to SMS, email, dialler, calendar or browser, no clipboard writes other than the user-tapped **Copy** button for prepared reminder texts and **Copy link** for a shared wishlist, no `FileProvider`/content providers, no exported components besides the launcher, and no app widgets or shortcuts that expose data. A lint check in CI fails the build if an `Intent` to another app or a `ClipboardManager` call appears outside the one allowed copy function. |
| Screens | No contact data in notifications or app-switcher previews; screenshots allowed (it's a library, not a bank). |
| Lost phone | The owner unpairs it in the web UI (Users and devices); the token stops working immediately. |
| Release | Signed release builds with R8 shrinking; signing key kept offline with a backup. |
| Standard | Use OWASP MASVS (mobile app security standard) level L1 as the checklist. |

## Data handling

- No telemetry, analytics or crash reporting to third parties. Outbound traffic goes only to the enabled metadata providers, and only with ISBNs, barcodes, catalogue numbers or titles. Never with personal data.
- Friends' contact data is entered by hand, stays on the NAS, and can be exported or deleted per person. A family library is a private household use, so GDPR obligations do not apply in the usual way. Even so, the app treats contacts as personal data: minimal fields, no import from the phone, deletion that keeps history anonymous.
- Photos have their GPS data removed before storage.
- There is no cloud text recognition; photos never leave the NAS (see below).
- Discogs attribution and disclaimer are shown wherever Discogs data appears, as its API terms require.

## Privacy principle: no tracking

**Rule: no tracking by Microsoft, Google or anyone else.** No telemetry, analytics, crash reporting, advertising or vendor SDKs that report usage, in the NAS package or the phone app. Talking to catalogue APIs to look up books and records is fine and expected; those requests carry only what the lookup needs (an ISBN, barcode, catalogue number, or title and author).

This is a design rule for every future change. A new dependency or library must be checked for telemetry or "phone home" behaviour before it is added, and a new outbound connection needs an entry in the table below.

**Every outbound connection SynLibris can make**

| Connection | From | What is sent | Default | Notes |
|---|---|---|---|---|
| Biblioteka Narodowa (data.bn.org.pl), e-ISBN (e-isbn.pl) | NAS | ISBN, catalogue number, or title/author | **On** | Polish public institutions; the most important sources |
| DNB, BnF | NAS | ISBN/EAN or title/author | On | Public national libraries (metadata only; the DNB/MVB cover service is not used) |
| Open Library (Internet Archive) | NAS | ISBN or title/author | On | Non-profit |
| MusicBrainz, Cover Art Archive | NAS | Barcode, catalogue number, or artist/title | On | Non-profit (MetaBrainz) |
| Discogs | NAS | Barcode, catalogue number, or artist/title, **plus the user's personal token** | **Off** until the user enters a token | The token identifies the user's Discogs account, so the user decides |
| Google Books | NAS | ISBN, plus the user's API key | Off until a key is entered | A catalogue API like the others, but the key is tied to the user's Google account, so it is the user's choice. Useful for foreign covers |
| TMDB (The Movie Database) | NAS | Film title and year, plus the owner's API key | Off until a key is entered | Film details and posters; attribution shown |
| ISBNdb | NAS | ISBN, plus a paid key | Off | Commercial |
| Phone → NAS | Phone | Everything (it is the user's own server) | – | Only to the owner's configured address and port, certificate pinned |

**What never leaves the home** (no lookup needs it): the catalogue itself, reading status, ratings, loans, friends' contact data, photos (covers, title pages, ISBN photos), search queries made in the library, and usage data. There is no telemetry, crash reporting or analytics in either app.

**Measures that follow from the rule**

1. **No cloud AI**: the optional cloud vision model for title pages, mentioned in earlier drafts, is **removed**, because it would send photos to an AI vendor. All text recognition runs on the NAS ([C4 level 3: components](12-c4-l3-components.md)).
2. **No Google or other vendor SDKs on the phone**: ZXing for barcodes, no Google Play services, no Firebase, no crash reporting ([C4 level 3: components](12-c4-l3-components.md)). The Android app has no internet permission beyond reaching the NAS, and pins the NAS certificate (see below).
3. **No third-party libraries with telemetry**: OCR runs in SynLibris's own pure-Go engine instead of ONNX Runtime, whose official builds report to Microsoft ([ADR 0004](adr/0004-pure-go-ocr-runtime.md)). Every dependency is checked for telemetry or "phone home" behaviour before it is added, and CI fails if the built binary contains known telemetry endpoints (a `strings` check for hosts such as `events.data.microsoft.com`).
4. **Outbound allow-list in the server**: the HTTP client used by the lookup and media modules can only reach the catalogue and cover hosts in the table above. Anything else (for example a library trying to report usage) is refused and logged. The **Settings → Sources** page in the web UI ([Metadata and cover sources](09-metadata-and-cover-sources.md)) lists each provider and lets the user switch it on or off.
5. **Minimal requests**: requests contain only the identifier or search terms. The `User-Agent` names the app and its public project page, never the user's name or email. No cookies are kept between requests. Results are cached ([Metadata and cover sources](09-metadata-and-cover-sources.md)), which also keeps the load on the catalogues low.
6. **Offline mode** (optional convenience): one switch turns off all outbound connections. Useful for testing, or if a catalogue is down. The library, search, lending and OCR keep working; new items are added by hand or from cached data, and lookups are queued until the switch is turned back on.
7. **Web UI without third-party content**: no CDNs, web fonts or external scripts; covers are shown from the NAS's own copies, never hot-linked from providers.
8. **Remote access**: phones connect to the one address and port the owner sets; SynLibris uses no relays or vendor services (QuickConnect, Tailscale) that route traffic or metadata through third parties.
9. **Development and testing**: tests use recorded responses, not live services ([Quality: testing and CI](16-quality-testing-and-ci.md)). CI runs on GitHub, which only sees the source code, never library data.

Outside SynLibris's control and worth knowing: DSM itself contacts Synology (updates, Package Center, QuickConnect if enabled), and the phone's operating system contacts Google or the phone maker. SynLibris adds nothing to that traffic.

## Android permissions

| Permission | Why | When requested |
|---|---|---|
| `CAMERA` | Barcode scanning, photos of text, covers | First time the scanner opens |
| `INTERNET` | Talking to the NAS | Granted automatically |

That is the full list. The app does **not** ask for notifications, contacts, SMS, phone, calendar, storage or location:
- The app does not open SMS, email, dialler or calendar apps at all (nothing leaves the app except API calls to the NAS).
- Picking an existing photo uses the Android photo picker, which only brings a photo *into* the app and needs no storage permission. There is no export from the phone; exports are downloaded in the web UI.

## Licences and data flows of the NAS OCR

| Component | Licence | Network use |
|---|---|---|
| PaddleOCR models (PP-OCR detection and Latin recognition, exported to ONNX) | Apache 2.0 | None at run time. The model files are downloaded once when the package is **built** and shipped inside the SPK; the NAS never downloads models. (The Python PaddleOCR tools download models from Baidu's servers on first use. SynLibris does not use those tools.) |
| SynLibris OCR engine (`internal/ocr`, pure Go) | MIT | None. Replaces ONNX Runtime, whose official builds send usage telemetry to Microsoft by default ([ADR 0004](adr/0004-pure-go-ocr-runtime.md)). |
| gonum (matrix multiplication, pure Go) | BSD-3 | None |

Result: text recognition on the NAS works with **no internet connection at all**. This was checked by running the test with networking switched off (Linux network namespace): it still read the ISBN. Licences: all components are Apache 2.0, BSD or MIT, which allow use, modification and redistribution, including in a published package, with the licence texts included. The SPK contains a `THIRD_PARTY_LICENSES.md` file.

---
[Index](README.md) · [← Deployment: DSM package and Android app](14-deployment-dsm-and-android.md) · [Quality: testing and CI →](16-quality-testing-and-ci.md)
