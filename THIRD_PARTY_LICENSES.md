# Third-party software (NFR-170)

SynLibris is MIT-licensed. It ships the following third-party code; all licences are permissive and compatible with MIT. None of these components sends data anywhere (NFR-010).

## NAS server (`synlibrisd`, in the SPK)

| Component | Licence |
|---|---|
| Go standard library | BSD-3-Clause |
| modernc.org/sqlite (SQLite translated to Go; SQLite itself is public domain), modernc.org/libc, mathutil, memory | BSD-3-Clause |
| golang.org/x/crypto (Argon2id), x/image, x/sys, x/text, x/xerrors | BSD-3-Clause |
| github.com/makiuchi-d/gozxing (barcode decoding, QR codes) | MIT |
| github.com/google/uuid | BSD-3-Clause |
| github.com/dustin/go-humanize, github.com/mattn/go-isatty, github.com/ncruces/go-strftime | MIT |
| github.com/remyoudompheng/bigfft | BSD-3-Clause |
| gonum.org/v1/gonum (matrix multiplication for text recognition) | BSD-3-Clause |
| PaddleOCR PP-OCRv5 mobile models: text detection and Latin text recognition (PaddlePaddle, ONNX export from Hugging Face), in `models/` | Apache-2.0 |

Test-only (not shipped): go.yaml.in/yaml/v3 (MIT and Apache-2.0), to read `api/openapi.yaml` in the API schema test.

## Owner web UI (compiled into `synlibrisd`)

| Component | Licence |
|---|---|
| Svelte (runtime parts in the bundle) | MIT |
| Bootstrap 5.3.9 (stylesheet only, bundled; no JavaScript, no CDN) | MIT |

Build and test tools (not shipped): Vite, @sveltejs/vite-plugin-svelte, svelte-check, TypeScript (Apache-2.0), Vitest, @testing-library/svelte, @testing-library/user-event, jsdom (MIT); playwright-core, axe-core (Apache-2.0, MPL-2.0; browser tests only).

## Android app

| Component | Licence |
|---|---|
| Kotlin standard library, kotlinx.coroutines, kotlinx.serialization | Apache-2.0 |
| AndroidX (Activity, Core, Lifecycle, Compose, Material 3, CameraX, ExifInterface) | Apache-2.0 |
| zxing-cpp Android wrapper (`io.github.zxing-cpp:android`) | Apache-2.0 |
| OkHttp, Okio | Apache-2.0 |

Test-only (not shipped): JUnit 4 (EPL-1.0), OkHttp MockWebServer and okhttp-tls (Apache-2.0), SnakeYAML (Apache-2.0), kotlinx-coroutines-test (Apache-2.0), Robolectric (MIT) and Roborazzi (Apache-2.0) for the screenshot tests.

The full copyright notices and licence texts are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt). The SPK contains both files in `share/`, and the Android app carries the notices as `assets/THIRD_PARTY_NOTICES.txt`.

Catalogue data fetched at run time (Biblioteka Narodowa, DNB, BnF: CC0 or open licences; Open Library; Google Books with the owner's key) is used under each source's own terms; see design chapter 09.
