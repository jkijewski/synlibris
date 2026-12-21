# SynLibris Android app

The phone app for the family: scan barcodes, photograph covers, search, browse the library, lend and return, keep a wishlist and show shared lists. It is a thin client (APP-010): everything is read and written on the NAS; the phone keeps only its pairing and a small cover cache. User documentation: [docs/user](../docs/user/README.md).

## Build

Needs JDK 17 or newer and the Android SDK with platform 37.1 (`sdk.dir` in `local.properties`, which git ignores).

```sh
./gradlew assembleDebug              # app/build/outputs/apk/debug/
./gradlew testDebugUnitTest lintDebug
./gradlew assembleRelease            # signed only with the release key, see docs/development/release.md
```

The version comes from the repository's [`VERSION`](../VERSION) file. All library versions are in [`gradle/libs.versions.toml`](gradle/libs.versions.toml).

## Layout

| Package | Contents |
|---|---|
| `data/` | API client and models (`Api.kt`, `Models.kt`, `LendingModels.kt`, `LookupModels.kt`), pinned HTTPS client (`Net.kt`), pairing QR and API version check (`Pairing.kt`), home/remote address choice (`Route.kt`), encrypted pairing storage (`Store.kt`), cover cache, photo handling |
| `ui/` | `AppModel.kt` (screen stack and state, kept across rotation and process death), `Root.kt` (start, pairing, navigation, settings), one file per area: library and item, scanning and results, check in library, loans, wishlist, shared lists, places |

## Rules and where they are kept

| Requirement | Where |
|---|---|
| Only CAMERA and INTERNET (APP-050) | `AndroidManifest.xml` removes what libraries add; `scripts/check-privacy.sh` checks the merged release manifest in CI |
| No backup, HTTPS only (APP-020, APP-030) | `allowBackup=false`, `data_extraction_rules.xml`, `network_security_config.xml` |
| Certificate pinning (APP-020) | `data/Net.kt`: the fingerprint from the pairing QR code |
| Pairing encrypted with a Keystore key (APP-030) | `data/Store.kt` |
| Home address first, remote only away (APP-015) | `data/Route.kt`, `NasRouteTest` |
| Barcodes and QR codes with zxing-cpp, no Google SDKs (APP-060) | `ui/Camera.kt` |
| API version check (APP-080) | `data/Pairing.kt` `ApiCompat`, `ui/Root.kt` |
| API fields match the contract | `OpenApiContractTest` reads `api/openapi.yaml` |
| English only (APP-100) | `res/values`; `localeFilters` drops library translations |
| Shares nothing with other apps (APP-040) | no share intents or providers; the only clipboard writes are the Copy buttons on reminder texts and wishlist links |

## Tests

Unit tests run on the JVM (`./gradlew testDebugUnitTest`): the API client against a local mock server with a self-signed certificate (so pinning is tested), address routing, version checks, pairing codes, saved screens and the OpenAPI contract. Screenshot tests render real screens with demo data; they produce the phone pictures in the main README.
