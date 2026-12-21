*SynLibris design · Part V: Deployment and cross-cutting concerns*

# Quality: testing, speed, accessibility and CI

## Testing strategy

- **Domain unit tests** for every module (no database, no network): due-date rules, status transitions, ISBN/EAN validation, merge rules, typo correction.
- **Adapter tests against recorded responses**: one real response per provider (the ones gathered while writing this document) is saved as a fixture. Tests never call the live APIs, so development does not load BN, Discogs or MusicBrainz ([Metadata and cover sources](09-metadata-and-cover-sources.md); at the maintainer's request). A separate, manually started "provider smoke test" makes one call per provider at most once a day.
- **SQLite tests** run against a real temporary database (including FTS5 and the search test set from [C4 level 4: data model, storage, search and API](13-c4-l4-code-data-model-and-api.md)).
- **Photo classification set**: photos of barcodes, printed ISBNs, covers and title pages (books, records, films) with the expected kind; a change must not lower the share of correctly classified photos.
- **Import tests**: a synthetic My Library CSV that reproduces the problems found in the real export (Polish headers, ISBN typos, mojibake, trailing ` /`, duplicates). The real export is never committed. A JSON export → import round trip must give back the same library.
- **Shared-list leak test**: the shared list JSON is checked against the field allow-list, and items marked Never expose must never appear.
- **OCR regression set**: real photos of covers and ISBNs with the expected text, plus synthetic test images; a change to the OCR pipeline must not lower the score. The tests need the models (`ocr/fetch-models.sh`).
- **API contract tests**: the server's answers are checked against `api/openapi.yaml`, and an Android unit test checks that every field the hand-written client reads is in the same file with the same type.
- **Android**: unit tests for the API client (against a local mock server with a self-signed certificate, so pinning is tested too), address routing, version checks, pairing codes and saved screens; screenshot tests render the real screens with demo data (Robolectric); Android lint with zero warnings; a manual test round on a real phone over USB (adb) before each release.
- **Web UI**: component tests (Vitest, Testing Library) for the forms with rules (lend dialog, copy editor, item form), a type check with `svelte-check`, and a browser smoke and accessibility test (Playwright, axe-core) against a real server.
- **Package tests**: install, upgrade from the previous version, uninstall-and-reinstall (data kept), restore from backup, by hand on a real NAS before each release.

## Speed targets and progress feedback

Targets on the owner's DS220+ (decided 5 December 2026 as targets to try; measured in M0 and M1, and re-checked before each release on a fixed test set):

| Action | Target |
|---|---|
| Barcode scan → confirmation card (cached or fast source) | under 2 s |
| Photo → recognised result | under 5 s |
| Search while typing, 10,000 items | under 0.3 s |
| Opening a list or an item page | under 1 s |

Whatever takes longer than about half a second shows that it is working, so the user never wonders whether the app froze:
- a **spinner** for short waits (lookup, search, saving);
- a **progress bar with steps** for photos ("Uploading… Reading text… Searching catalogues…"), with Cancel;
- a **progress meter with counts** for long jobs in the web UI (import, enrichment, covers, backup), as described in [Import, export, backup and restore](08-import-export-backup.md);
- if the NAS doesn't answer within 30 s (60 s for a photo), the wait ends with "NAS not reachable" and Retry, never an endless spinner.

## Accessibility

Basics in v1, following Android's accessibility guidelines and WCAG 2.1 level AA for the web UI (decided 5 December 2026: "do your best"):
- **Screen readers**: every button and icon has a spoken label (TalkBack on Android, screen readers in the browser); covers have the title as their description; the scan result is announced aloud.
- **Text size**: the app follows the phone's font size and display size settings without cutting off text.
- **Contrast and colour**: enough contrast in light and dark themes; status is never shown by colour alone (lent out has an icon and a word, not just a colour).
- **Touch and keyboard**: touch targets at least 48 dp; the web UI works with the keyboard alone, with visible focus.
- **Scanning without seeing well**: vibration and a sound when a barcode is read, and the photo button can also be used when the barcode is hard to aim at.
- **Checks**: Android Accessibility Scanner and Compose UI checks in tests, and an automated accessibility check (axe-core, run locally in CI, no cloud service) for the web UI.

## Continuous integration

GitHub Actions on every push: `gofmt`, `go vet`, `staticcheck`, `govulncheck` (tool versions pinned in `scripts/check-tools.sh`), unit and adapter tests with the race detector (including the architecture test of module table ownership and imports, [ADR 0005](adr/0005-module-table-ownership.md), and the check of API answers against `api/openapi.yaml`), the web UI type check (`svelte-check` on JSDoc types), component tests and build, the browser smoke and accessibility test, Android unit tests, lint and release build, the privacy checks of the merged app manifest, and the SPKs for x86_64 and armv8 as build artifacts; actions are pinned by commit, Dependabot proposes updates. `scripts/check.sh` runs the server and web checks locally. Go fuzz tests cover the catalogue parsers and the CSV import. A tag `v<version>` runs the release workflow: every CI check, then both SPKs, their signed build provenance, `SHA256SUMS` and a draft GitHub release with the changelog section. The APK is signed and attached on the maintainer's computer (`scripts/release-apk.sh`), because the release key never goes to GitHub; the maintainer checks the draft and publishes it ([release guide](../docs/development/release.md)).

---
[Index](README.md) · [← Security and privacy](15-security-and-privacy.md) · [Repository layout and delivery plan →](17-repository-and-delivery-plan.md)
