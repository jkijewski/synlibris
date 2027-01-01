# Platform, privacy, security and quality

**Prefix**: NFR · **Version**: 0.1 · **Status**: Approved · **Design**: [11](../design-docs/11-c4-l2-containers.md)–[16](../design-docs/16-quality-testing-and-ci.md)

## Scope

Requirements that cut across all features: privacy, security, the DSM package, the API contract, speed, operations, licences and tests.

## Requirements

### Privacy

### NFR-010 No tracking
**Priority**: Must · **Milestone**: M0 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#privacy-principle-no-tracking)

Neither the package nor the app MAY contain telemetry, analytics, crash reporting, advertising or vendor SDKs that report usage, or send photos or text to any cloud AI. Catalogue lookups carrying only codes or search words are allowed. Every new dependency MUST be checked for "phone home" behaviour before it is added.

### NFR-020 Telemetry check in CI
**Priority**: Must · **Milestone**: M1 · **Status**: Partly implemented (privacy check written, CI not run yet) · **Design**: [15](../design-docs/15-security-and-privacy.md#privacy-principle-no-tracking)

CI MUST fail if a built binary or APK contains known telemetry endpoints (for example `events.data.microsoft.com`, Firebase, Google Analytics hosts). Text recognition MUST NOT use a runtime that reports usage: the OCR models run in SynLibris's own pure-Go interpreter ([ADR 0004](../design-docs/adr/0004-pure-go-ocr-runtime.md)), and the models are fetched when the package is built, never by the NAS.

### NFR-030 Known outbound connections only
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#privacy-principle-no-tracking)

Every outbound connection MUST be listed in the design's connection table and enforced by the allow-list (LKP-110); adding one requires updating both.

### NFR-040 Offline mode
**Priority**: Should · **Milestone**: M4 · **Status**: Partly implemented (NAS offline switch only) · **Design**: [15](../design-docs/15-security-and-privacy.md#privacy-principle-no-tracking)

One owner switch SHOULD stop all outbound connections; library, search, lending and OCR keep working, and lookups are queued until it is switched off.

### Security

### NFR-050 Unprivileged package and minimal exposure
**Priority**: Must · **Milestone**: M0 · **Status**: Implemented · **Design**: [14](../design-docs/14-deployment-dsm-and-android.md), [15](../design-docs/15-security-and-privacy.md)

`synlibrisd` MUST run as the DSM `package` user, listen only on `127.0.0.1` (app API 8787, shares 8788, web UI and owner API 8789, [ADR 0003](../design-docs/adr/0003-three-local-listeners.md)), make no shell-outs, and be reached only through DSM reverse-proxy rules: the dedicated app port (ACC-090), the dedicated share port (SHARE-080) and the `/synlibris` alias for the web UI.

### NFR-060 Input and upload safety
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#recommendations-for-the-backend-dsm)

The NAS MUST validate requests against the OpenAPI schemas, use only parameterised SQL and escaped FTS5 tokens, limit photos to 15 MB and imports to 50 MB, decode images with pixel and memory limits (50 megapixels, 210 MB, one picture at a time), strip EXIF (including GPS) from stored photos, reject `../` paths and oversized totals in archives, and parse XML without external entities.

**Acceptance**
- Given a photo with GPS EXIF, then the stored file has no EXIF location.
- Given a zip entry `../../etc/x`, then the import is refused.
- Given a small import file that unpacks to more than 2 million cells or 100 MB of worksheet, or an export whose `library.json` unpacks to more than 64 MB, then it is refused before it fills the memory.
- Given more than 4 photo requests at once, then the next one waits up to 15 seconds and is then answered "busy" (429).

### NFR-070 Secrets and logs
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [12](../design-docs/12-c4-l3-components.md)

Keys and tokens MUST be encrypted at rest with a key readable only by the package user; logs (structured JSON, rotated, in `/var/log/packages/`) MUST NOT contain keys, tokens, passwords, contact details or emails. Error messages shown in the apps or the web UI, or saved in the database, MUST NOT contain them either; the web address of a failed request is left out, because it can hold a key.

**Acceptance**
- Given a test run that saves a Discogs token and a friend's email, then neither appears in the log file.

### Package and storage

### NFR-080 Native DSM package
**Priority**: Must · **Milestone**: M0 (hello world), M1 · **Status**: Implemented · **Design**: [14](../design-docs/14-deployment-dsm-and-android.md)

SynLibris MUST install as an SPK on DSM 7.2+ (`os_min_ver` 7.2), first for x86_64 (DS220+), with `data-share` (shared folder `SynLibris`, kept on uninstall), `webservice` and `port-config` resources, and no Docker. aarch64 MUST be added before publication (M5); armv7 later without OCR.

**Acceptance**
- Given the DS220+, then install, upgrade, uninstall-and-reinstall (data kept) and restore pass the package test (NFR-150).

### NFR-090 Upgrades and migrations
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [14](../design-docs/14-deployment-dsm-and-android.md#dsm-specific-considerations)

`preupgrade` MUST back up the database; numbered forward-only migrations run at start; the NAS MUST refuse to start against a newer schema than it knows.

### NFR-100 Storage engine and resources
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [13](../design-docs/13-c4-l4-code-data-model-and-api.md#storage-engine), [14](../design-docs/14-deployment-dsm-and-android.md#dsm-specific-considerations)

Data MUST be in one SQLite file (WAL, `synchronous=NORMAL`, foreign keys on, FTS5) in the shared folder, with covers beside it; memory SHOULD stay under 150 MB at peak with OCR (models unloaded after 10 min idle) and under 50 MB without; background work MUST NOT poll or wake disks needlessly.

### Speed

### NFR-110 Speed targets
**Priority**: Should · **Milestone**: M0 (measure), M1–M2 · **Status**: Partly implemented (not measured on the DS220+) · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#speed-targets-and-progress-feedback)

On the DS220+ the NAS SHOULD meet: barcode scan → confirmation card under 2 s (cached or fast source); photo → recognised result under 5 s; search while typing under 0.3 s with 10,000 items; list or item page under 1 s. They are measured on a fixed test set before each release; a miss is reported, not hidden (photos with text are expected to take 5–10 s, [ADR 0004](../design-docs/adr/0004-pure-go-ocr-runtime.md)). Waits show progress (APP-110).

### API

### NFR-120 OpenAPI contract
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [13](../design-docs/13-c4-l4-code-data-model-and-api.md#rest-api-v1-json)

`api/openapi.yaml` (OpenAPI 3.1) MUST be the contract; the server routes and the Android client are generated from it, and contract tests check the server against it. Create requests MUST accept an `Idempotency-Key`; updates MUST use ETags (`If-Match`).

### NFR-130 API version
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#phonenas-connection)

`GET /api/v1/version` MUST return the API version and the oldest compatible API version, independent of the package version. The API version changes only when the interface changes; within `/api/v1` changes are additive only.

**Acceptance**
- Given a package release with no API change, then the API version is unchanged.

### NFR-140 Health
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [12](../design-docs/12-c4-l3-components.md)

`GET /api/v1/health` MUST report database, disk space, last backup, job queue and source status; the `start-stop-status` script uses it.

### Quality

### NFR-150 Test sets
**Priority**: Must · **Milestone**: M1 onward · **Status**: Partly implemented (small synthetic sets; real photo set open) · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#testing-strategy)

The repository MUST hold: recorded provider responses (tests never call live sources; a manual smoke test makes at most one call per source per day); the search test set; the OCR and photo-classification sets; a synthetic My Library fixture; the JSON round-trip test; the shared-list leak test; package tests on a DSM VM and the DS220+.

### NFR-160 CI
**Priority**: Must · **Milestone**: M1 · **Status**: Partly implemented (CI and release workflows written; they first run when the public repository is pushed. The APK is signed on the maintainer's computer, not in CI: decided 2026-12-21) · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#continuous-integration)

Every push MUST run `go vet`, `staticcheck`, import-boundary rules (the architecture test, ADR 0005), `govulncheck`, unit and adapter tests, Android lint (including APP-040's rule) and tests, the telemetry check and accessibility checks; tags build SPKs and a signed APK with checksums. Decided 2026-12-21: the release key never goes to GitHub, so the tag builds the SPKs, checksums and a draft release, and the maintainer signs and attaches the APK with `scripts/release-apk.sh`.

### NFR-170 Licences
**Priority**: Must · **Milestone**: M0 · **Status**: Implemented · **Design**: [17](../design-docs/17-repository-and-delivery-plan.md#licence-and-publication)

The project is MIT-licensed; dependencies MUST be MIT-compatible (no GPL), listed in `THIRD_PARTY_LICENSES` with Apache 2.0 `NOTICE` files kept. The project holds no API keys of its own.

### NFR-200 Debug mode for test builds
**Priority**: Should · **Milestone**: M2 (test builds only) · **Status**: Implemented (decided 2026-12-09; release builds without it since 2026-12-18) · **Design**: [16](../design-docs/16-quality-testing-and-ci.md)

The owner MAY switch on a debug mode in Settings → Debug mode; it MUST be off by default. While it is on, the NAS MUST keep a copy of every photo sent to `/recognize` with a sidecar holding the step timings (decode, barcode, model load, OCR, each catalogue source, lookup), every OCR text line, the codes found, the outcome, the user and device, and whether the phone had stopped waiting; it MUST keep at most 200 photos for at most 14 days, in `debug-photos/` of the admins-only shared folder, and the owner MUST be able to view and delete them in the web UI. Paired phones learn the switch from `/auth/me` and then show timings and error details. Without debug mode the NAS keeps no photo and logs only one timing line per photo.

Debug mode MUST exist only in test builds (`SYNLIBRIS_TEST_BUILD=yes spk/build.sh`): a release build has no debug settings section and no photo list (404), keeps no photo, never tells the apps to show details, and on start removes a `debug-photos/` folder that a test build left.

**Acceptance**
- Given debug mode is off, when a phone sends a photo, then no photo is kept and the answer has no `debug` part.
- Given debug mode is on, when a phone sends a photo, then the web UI lists it with its timings and the text the NAS read, and the answer to the phone has a `debug` part.
- Given 201 kept photos, then the oldest is removed.
- Given a release build, then `GET /api/v1/settings/debug` answers 404, no photo is kept, and a `debug-photos/` folder left by a test build is removed at start.

## Open points

- OCR runtime: decided in [ADR 0004](../design-docs/adr/0004-pure-go-ocr-runtime.md) (pure Go, no ONNX Runtime; Accepted 2026-12-08). Speed and memory on the DS220+ still to be measured.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
