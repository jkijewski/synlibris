# Making a release

SynLibris has one version for everything in a release: the DSM package, the web UI and the Android app.

| File | What it holds |
|---|---|
| [`VERSION`](../../VERSION) | The release, following [Semantic Versioning](https://semver.org/), for example `1.0.0` |
| [`BUILD`](../../BUILD) | The build number, raised by one for **every** build that gets installed anywhere (`scripts/next-build.sh`). It never goes down, so DSM and Android always see a newer build, even when the git history starts again. |

| Part | Version it gets |
|---|---|
| DSM package | `<VERSION>-<BUILD>`, for example `1.0.0-121`. The same commit always builds the same bytes. |
| Android app | `versionName` = `<VERSION>-<BUILD>`; `versionCode` = major × 10,000,000 + minor × 100,000 + patch × 1,000 + build (1.0.0-121 → 10000121) |
| REST API | its own `major.minor` (`app.APIVersion` and `api/openapi.yaml`); minor goes up with every backwards-compatible addition |

## Release signing key

Android only installs an update that is signed with the same key as the installed app, so every release APK is signed with one key that the maintainer keeps outside the repository. **If the key is lost, every user has to uninstall the app and pair it again.** The key never goes to GitHub: the APK is signed on the maintainer's computer.

The certificate of the SynLibris release key has this SHA-256 fingerprint; check it with `apksigner verify --print-certs synlibris-<version>.apk`:

```
a7:61:c6:f5:b0:71:51:15:64:f0:16:72:2d:95:e4:da:9d:cf:7c:92:9d:14:4a:40:6d:e4:70:01:8f:aa:90:59
```

How the key was made (once, with `keytool` from any JDK):

```sh
mkdir -p ~/synlibris-keys && chmod 700 ~/synlibris-keys
keytool -genkeypair -v \
  -keystore ~/synlibris-keys/synlibris-release.jks \
  -alias synlibris -keyalg RSA -keysize 4096 -validity 36500 \
  -dname "CN=SynLibris"
```

Keep a backup of the keystore **and** its password away from this computer (for example an encrypted USB stick and a password manager); both are needed. Gradle finds the key through `android/keystore.properties` (ignored by git, `chmod 600`):

```properties
storeFile=/home/<you>/synlibris-keys/synlibris-release.jks
storePassword=<password>
keyAlias=synlibris
```

or through the environment variables `SYNLIBRIS_KEYSTORE`, `SYNLIBRIS_KEYSTORE_PASSWORD`, `SYNLIBRIS_KEY_ALIAS` and `SYNLIBRIS_KEY_PASSWORD`. Without a key the release APK is unsigned and cannot be installed.

## A test build

For every build you install on a NAS or a phone, including your own test builds:

1. `scripts/next-build.sh` raises `BUILD` and prints the new version, for example `1.0.0-122`. Commit `BUILD` together with the change.
2. `spk/build.sh x86_64` → `dist/synlibris-1.0.0-122-x86_64.spk`. `SYNLIBRIS_TEST_BUILD=yes spk/build.sh` makes a test build with the owner's debug mode (NFR-200); release builds have none.
3. `scripts/release-apk.sh` → `dist/synlibris-1.0.0-122.apk`, signed with the release key, so it installs over the app on the phone.

## A release

### 1. Before

1. All checks pass: `scripts/check.sh`; in `android/`: `./gradlew testDebugUnitTest lintDebug assembleRelease`; `scripts/check-privacy.sh`; the browser smoke test (`cd web && npm run e2e`, see [web/e2e](../../web/e2e/smoke.mjs)).
2. Raise `VERSION` for a new release (not for test builds), and `BUILD` with `scripts/next-build.sh`. A new REST API minor version goes in the same change as the API.
3. Move the *Unreleased* entries in [`CHANGELOG.md`](../../CHANGELOG.md) under the new version with today's date.
4. Commit: `Release 1.2.0`.

### 2. Tag: GitHub builds the packages

```sh
git tag -a v1.2.0 -m "SynLibris 1.2.0"
git push origin main v1.2.0
```

The tag starts [`.github/workflows/release.yml`](../../.github/workflows/release.yml). It runs every CI check, checks that the tag matches `VERSION`, builds the x86_64 and armv8 packages, signs their build provenance, and creates a **draft** release with both packages, `SHA256SUMS` and the changelog section as its text ([`scripts/release-notes.sh`](../../scripts/release-notes.sh)). Nothing is public yet.

### 3. Sign and attach the APK on your computer

```sh
git checkout v1.2.0
scripts/release-apk.sh --upload
```

It builds the release APK from the tag, signs it with the release key, checks the signature, prints the certificate fingerprint (it must match the one above) and attaches the APK and the updated `SHA256SUMS` to the draft release. It needs the `gh` command, signed in to GitHub; without `--upload` it only writes `dist/`.

### 4. Check and publish

1. Download the draft's files, run `sha256sum -c SHA256SUMS`, and install the x86_64 package and the APK the way a user would ([user guide](../user/install.md)).
2. Publish the draft on GitHub.

The armv8 package is marked experimental and completely untested in the changelog, the README and every release text: the maintainer has no ARM Synology. That stays until someone reports it running on ARM hardware.

## The first public commit

The public repository starts with one commit, without the private history:

```sh
scripts/make-public-tree.sh ../synlibris-public
```

It copies the files of the current commit (nothing that git ignores) into a new folder, checks them for private things, and makes one commit authored by the GitHub no-reply address. The checks look for keystores, secret files, databases, home-folder paths and e-mail addresses, plus every word listed in `../private-patterns.txt` (next to the repository, never in it: your e-mail address, public IP, DDNS name, NAS name). If anything is found, nothing is committed.

Before the first push, create the repository on GitHub and turn on: private vulnerability reporting ([SECURITY.md](../../SECURITY.md) promises it), secret scanning with push protection, Dependabot alerts, and branch protection on `main` (CI must pass).

## The text recognition models

The PaddleOCR models are not in git. [`ocr/fetch-models.sh`](../../ocr/fetch-models.sh) downloads a pinned Hugging Face revision and checks every file against its SHA-256. When Hugging Face does not answer, it takes the same files from the GitHub release `ocr-models-1` (the checksums are the same).

Create that release once, after the first push: a release (not a draft, not "latest") tagged `ocr-models-1` with the four files named `<folder>-<file>`, for example `PP-OCRv5_mobile_det-inference.onnx` from `ocr/models/PP-OCRv5_mobile_det/inference.onnx`.

To move to newer models, change the revision and the checksums in the script together, run `go test ./internal/ocr/...` (the recognition tests read real cover photos), compare recognition on a few covers by hand, and record the change in the changelog, in `THIRD_PARTY_LICENSES.md` if the licence changed, and as a new `ocr-models-<n>` release.
