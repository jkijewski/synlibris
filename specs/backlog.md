# Backlog by milestone

Generated from the spec files (requirements by their first milestone; "also" means later parts of the same requirement). The Status column follows each requirement's status in its spec file (first marked by Ada's decision, 2026-12-09: built requirements count as Implemented after local test runs until CI runs). Update it in the same change as the specs. Milestones are from the [delivery plan](../design-docs/17-repository-and-delivery-plan.md).

## M0 Spike: tasks before the first requirement

- [x] Create the Go module, Gradle project, `api/openapi.yaml` skeleton and CI workflow (NFR-120, NFR-160). The workflows first run when the public repository is pushed.
- [x] "Hello world" SPK running as `package` on the DS220+, reached through a DSM reverse-proxy rule on a dedicated port (NFR-050, NFR-080).
- [x] ~~Build ONNX Runtime from source~~: replaced by the pure-Go OCR runtime ([ADR 0004](../design-docs/adr/0004-pure-go-ocr-runtime.md)).
- [ ] Time OCR on the DS220+ (NFR-110). Not a blocker (decided 2026-12-09).
- [ ] Collect 20–30 real photos (barcodes, ISBN pages, covers, title pages, labels) for the OCR and classification sets (NFR-150). Debug mode (NFR-200) can gather them.
- [ ] Check Google Books covers for Polish books and TMDB film matching with the owner's keys, a few calls each (LKP open points). Not a blocker (decided 2026-12-09).
- [x] Choose the web UI framework: Svelte ([ADR 0002](../design-docs/adr/0002-web-ui-framework-svelte.md)).

## M0 Spike

| ID | Requirement | Priority | Spec | Status |
|---|---|---|---|---|
| NFR-010 | No tracking | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-010-no-tracking) | ✅ Implemented |
| NFR-050 | Unprivileged package and minimal exposure | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-050-unprivileged-package-and-minimal-exposure) | ✅ Implemented |
| NFR-080 | Native DSM package (also M1) | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-080-native-dsm-package) | ✅ Implemented |
| NFR-110 | Speed targets (also M1, M2) | Should | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-110-speed-targets) | ◐ Partly |
| NFR-170 | Licences | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-170-licences) | ✅ Implemented |

## M1 Backend MVP

| ID | Requirement | Priority | Spec | Status |
|---|---|---|---|---|
| ACC-010 | Owner created at install | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-010-owner-created-at-install) | ✅ Implemented |
| ACC-020 | Web UI login | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-020-web-ui-login) | ✅ Implemented |
| ACC-030 | Owner password reset by a DSM administrator | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-030-owner-password-reset-by-a-dsm-administrator) | ✅ Implemented |
| CAT-010 | Item and copy | Must | [cat-catalogue.md](cat-catalogue.md#cat-010-item-and-copy) | ✅ Implemented |
| CAT-020 | Media types (also M3, M3b) | Must | [cat-catalogue.md](cat-catalogue.md#cat-020-media-types) | ✅ Implemented |
| CAT-030 | Edit and soft delete | Must | [cat-catalogue.md](cat-catalogue.md#cat-030-edit-and-soft-delete) | ✅ Implemented |
| CAT-040 | Collection status of a copy | Must | [cat-catalogue.md](cat-catalogue.md#cat-040-collection-status-of-a-copy) | ✅ Implemented |
| FAM-010 | Permissions enforced on the NAS | Must | [fam-family-and-history.md](fam-family-and-history.md#fam-010-permissions-enforced-on-the-nas) | ✅ Implemented |
| FAM-040 | History of every change | Must | [fam-family-and-history.md](fam-family-and-history.md#fam-040-history-of-every-change) | ✅ Implemented |
| LKP-010 | Code normalisation | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-010-code-normalisation) | ✅ Implemented |
| LKP-020 | Classification and routing | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-020-classification-and-routing) | ✅ Implemented |
| LKP-030 | Provider chains (also M3, M3b) | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-030-provider-chains) | ✅ Implemented |
| LKP-040 | Merge with per-field source | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-040-merge-with-per-field-source) | ✅ Implemented |
| LKP-050 | Timeouts and streaming | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-050-timeouts-and-streaming) | ✅ Implemented |
| LKP-060 | Cache | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-060-cache) | ✅ Implemented |
| LKP-070 | Rate limit and daily budget per source | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-070-rate-limit-and-daily-budget-per-source) | ✅ Implemented |
| LKP-080 | Back-off on 429 and 503 | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-080-back-off-on-429-and-503) | ✅ Implemented |
| LKP-090 | Owner's credentials (also M3, M3b) | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-090-owners-credentials) | ✅ Implemented |
| LKP-100 | Test connection | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-100-test-connection) | ✅ Implemented |
| LKP-110 | Outbound allow-list | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-110-outbound-allow-list) | ✅ Implemented |
| LKP-130 | Cover sources and storage | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-130-cover-sources-and-storage) | ✅ Implemented |
| NFR-020 | Telemetry check in CI | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-020-telemetry-check-in-ci) | ◐ Partly |
| NFR-030 | Known outbound connections only | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-030-known-outbound-connections-only) | ✅ Implemented |
| NFR-060 | Input and upload safety | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-060-input-and-upload-safety) | ✅ Implemented |
| NFR-070 | Secrets and logs | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-070-secrets-and-logs) | ✅ Implemented |
| NFR-090 | Upgrades and migrations | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-090-upgrades-and-migrations) | ✅ Implemented |
| NFR-100 | Storage engine and resources | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-100-storage-engine-and-resources) | ✅ Implemented |
| NFR-120 | OpenAPI contract | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-120-openapi-contract) | ✅ Implemented |
| NFR-130 | API version | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-130-api-version) | ✅ Implemented |
| NFR-140 | Health | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-140-health) | ✅ Implemented |
| NFR-150 | Test sets | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-150-test-sets) | ◐ Partly |
| NFR-160 | CI | Must | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-160-ci) | ◐ Partly |
| SRCH-010 | One search box over the library | Must | [srch-search-and-reports.md](srch-search-and-reports.md#srch-010-one-search-box-over-the-library) | ✅ Implemented |
| SRCH-020 | Folded text | Must | [srch-search-and-reports.md](srch-search-and-reports.md#srch-020-folded-text) | ✅ Implemented |
| SRCH-030 | Typo tolerance | Must | [srch-search-and-reports.md](srch-search-and-reports.md#srch-030-typo-tolerance) | ✅ Implemented |
| SRCH-050 | Paging | Must | [srch-search-and-reports.md](srch-search-and-reports.md#srch-050-paging) | ✅ Implemented |
| WEB-010 | Owner-only single-page app | Must | [web-web-ui.md](web-web-ui.md#web-010-owner-only-single-page-app) | ✅ Implemented |
| WEB-030 | Library views and bulk edit (also M5) | Must | [web-web-ui.md](web-web-ui.md#web-030-library-views-and-bulk-edit) | ◐ Partly (rest in 1.1) |
| WEB-050 | Settings (also M2, M4) | Must | [web-web-ui.md](web-web-ui.md#web-050-settings) | ◐ Partly |
| WEB-090 | Bootstrap layouts | Must | [web-web-ui.md](web-web-ui.md#web-090-bootstrap-layouts) | ✅ Implemented |

## M2 Android MVP

| ID | Requirement | Priority | Spec | Status |
|---|---|---|---|---|
| ACC-040 | Create and edit accounts | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-040-create-and-edit-accounts) | ✅ Implemented |
| ACC-050 | Pairing QR code | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-050-pairing-qr-code) | ✅ Implemented |
| ACC-060 | Pairing a phone | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-060-pairing-a-phone) | ✅ Implemented |
| ACC-070 | Paired devices list | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-070-paired-devices-list) | ✅ Implemented |
| ACC-080 | Unpairing | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-080-unpairing) | ✅ Implemented |
| ACC-090 | Local and remote app address, dedicated port | Must | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-090-local-and-remote-app-address-dedicated-port) | ✅ Implemented |
| ADD-010 | Manual entry is the last resort | Must | [add-adding-items.md](add-adding-items.md#add-010-manual-entry-is-the-last-resort) | ✅ Implemented |
| ADD-020 | Pre-filled manual entry | Must | [add-adding-items.md](add-adding-items.md#add-020-pre-filled-manual-entry) | ✅ Implemented |
| ADD-030 | Purpose switch (also M4) | Must | [add-adding-items.md](add-adding-items.md#add-030-purpose-switch) | ✅ Implemented |
| ADD-040 | Live single scan | Must | [add-adding-items.md](add-adding-items.md#add-040-live-single-scan) | ✅ Implemented |
| ADD-060 | No connection, no scanning | Must | [add-adding-items.md](add-adding-items.md#add-060-no-connection-no-scanning) | ✅ Implemented |
| ADD-070 | One photo button, no modes | Must | [add-adding-items.md](add-adding-items.md#add-070-one-photo-button-no-modes) | ✅ Implemented |
| ADD-080 | Automatic classification on the NAS | Must | [add-adding-items.md](add-adding-items.md#add-080-automatic-classification-on-the-nas) | ✅ Implemented |
| ADD-090 | Cover and title-page matches need acceptance | Must | [add-adding-items.md](add-adding-items.md#add-090-cover-and-title-page-matches-need-acceptance) | ✅ Implemented |
| ADD-100 | Several numbers on one photo | Should | [add-adding-items.md](add-adding-items.md#add-100-several-numbers-on-one-photo) | ✅ Implemented |
| ADD-110 | Nothing recognised | Must | [add-adding-items.md](add-adding-items.md#add-110-nothing-recognised) | ✅ Implemented |
| ADD-120 | Photos kept with the item | Should | [add-adding-items.md](add-adding-items.md#add-120-photos-kept-with-the-item) | Approved |
| ADD-130 | Catalogue search by typed words | Must | [add-adding-items.md](add-adding-items.md#add-130-catalogue-search-by-typed-words) | ✅ Implemented |
| ADD-150 | Cover photo | Must | [add-adding-items.md](add-adding-items.md#add-150-cover-photo) | ✅ Implemented |
| ADD-155 | Choose the improved or the original cover | Should | [add-adding-items.md](add-adding-items.md#add-155-choose-the-improved-or-the-original-cover) | ✅ Implemented |
| ADD-160 | Scan next | Should | [add-adding-items.md](add-adding-items.md#add-160-scan-next) | ✅ Implemented |
| ADD-170 | Check in library | Should | [add-adding-items.md](add-adding-items.md#add-170-check-in-library) | ✅ Implemented |
| ADD-190 | Unknown record and film barcodes | Should | [add-adding-items.md](add-adding-items.md#add-190-unknown-record-and-film-barcodes) | ✅ Implemented |
| ADD-200 | Barcode country first | Should | [add-adding-items.md](add-adding-items.md#add-200-barcode-country-first) | ✅ Implemented |
| APP-010 | Online only | Must | [app-android-app.md](app-android-app.md#app-010-online-only) | ✅ Implemented |
| APP-015 | Local network first, remote only away from home | Must | [app-android-app.md](app-android-app.md#app-015-local-network-first-remote-only-away-from-home) | Approved |
| APP-020 | Certificate pinning and HTTPS only | Must | [app-android-app.md](app-android-app.md#app-020-certificate-pinning-and-https-only) | ✅ Implemented |
| APP-030 | Stored on the phone | Must | [app-android-app.md](app-android-app.md#app-030-stored-on-the-phone) | ✅ Implemented |
| APP-040 | Shares nothing with other apps | Must | [app-android-app.md](app-android-app.md#app-040-shares-nothing-with-other-apps) | ✅ Implemented |
| APP-050 | Permissions | Must | [app-android-app.md](app-android-app.md#app-050-permissions) | ✅ Implemented |
| APP-060 | No Google SDKs, no tracking | Must | [app-android-app.md](app-android-app.md#app-060-no-google-sdks-no-tracking) | ✅ Implemented |
| APP-070 | Screens (also M4) | Must | [app-android-app.md](app-android-app.md#app-070-screens) | ✅ Implemented |
| APP-080 | API version check | Must | [app-android-app.md](app-android-app.md#app-080-api-version-check) | ✅ Implemented |
| APP-090 | Minimum Android version | Must | [app-android-app.md](app-android-app.md#app-090-minimum-android-version) | ✅ Implemented |
| APP-100 | English user interface | Must | [app-android-app.md](app-android-app.md#app-100-english-user-interface) | ✅ Implemented |
| APP-110 | Feedback while waiting | Must | [app-android-app.md](app-android-app.md#app-110-feedback-while-waiting) | ✅ Implemented |
| APP-120 | Screen reader labels | Must | [app-android-app.md](app-android-app.md#app-120-screen-reader-labels) | ✅ Implemented |
| APP-125 | Tap the cover | Should | [app-android-app.md](app-android-app.md#app-125-tap-the-cover) | ✅ Implemented |
| APP-130 | Text size, contrast, colour | Must | [app-android-app.md](app-android-app.md#app-130-text-size-contrast-colour) | ✅ Implemented |
| APP-140 | Scan feedback | Should | [app-android-app.md](app-android-app.md#app-140-scan-feedback) | Approved |
| APP-150 | Accessibility checks | Should | [app-android-app.md](app-android-app.md#app-150-accessibility-checks) | Approved |
| CAT-050 | Removing asks why | Must | [cat-catalogue.md](cat-catalogue.md#cat-050-removing-asks-why) | ✅ Implemented |
| CAT-060 | Status switch in the library | Must | [cat-catalogue.md](cat-catalogue.md#cat-060-status-switch-in-the-library) | ✅ Implemented |
| CAT-070 | Never expose | Must | [cat-catalogue.md](cat-catalogue.md#cat-070-never-expose) | ✅ Implemented |
| CAT-130 | Reading status, rating, favourite per user | Must | [cat-catalogue.md](cat-catalogue.md#cat-130-reading-status-rating-favourite-per-user) | ✅ Implemented |
| FAM-020 | Undo instead of delete | Must | [fam-family-and-history.md](fam-family-and-history.md#fam-020-undo-instead-of-delete) | ✅ Implemented |
| FAM-030 | Guest view | Must | [fam-family-and-history.md](fam-family-and-history.md#fam-030-guest-view) | ✖ Withdrawn |
| FAM-050 | Item history and activity feed (also M4) | Must | [fam-family-and-history.md](fam-family-and-history.md#fam-050-item-history-and-activity-feed) | ◐ Partly (rest in 1.1) |
| FAM-060 | Removing a guest deletes their data | Must | [fam-family-and-history.md](fam-family-and-history.md#fam-060-removing-a-guest-deletes-their-data) | ✖ Withdrawn |
| SRCH-040 | Filters and sorting | Must | [srch-search-and-reports.md](srch-search-and-reports.md#srch-040-filters-and-sorting) | ✅ Implemented |
| WEB-040 | Users and devices | Must | [web-web-ui.md](web-web-ui.md#web-040-users-and-devices) | ✅ Implemented |
| WEB-080 | English and accessibility | Must | [web-web-ui.md](web-web-ui.md#web-080-english-and-accessibility) | ✅ Implemented |
| NFR-200 | Debug mode for test builds | Should | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-200-debug-mode-for-test-builds) | ✅ Implemented |
| LKP-170 | Owner's order of sources | Should | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-170-owners-order-of-sources) | ✅ Implemented |
| LKP-180 | Re-check items against the catalogues | Should | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-180-re-check-items-against-the-catalogues) | ✅ Implemented |

## M3 Music

| ID | Requirement | Priority | Spec | Status |
|---|---|---|---|---|
| ADD-140 | Catalogue-number variants | Must | [add-adding-items.md](add-adding-items.md#add-140-catalogue-number-variants) | ✅ Implemented |
| CAT-110 | Box sets | Should | [cat-catalogue.md](cat-catalogue.md#cat-110-box-sets) | ✅ Implemented |
| LKP-140 | Attribution | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-140-attribution) | ✅ Implemented |
| LKP-150 | Cover licence notes | Must | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-150-cover-licence-notes) | ✅ Implemented |
| LKP-160 | Fetch missing covers | Should | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-160-fetch-missing-covers) | ✅ Implemented |

## M4 Comfort

| ID | Requirement | Priority | Spec | Status |
|---|---|---|---|---|
| ACC-100 | Address change for paired phones | Should | [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md#acc-100-address-change-for-paired-phones) | Approved |
| ADD-050 | Batch scan | Must | [add-adding-items.md](add-adding-items.md#add-050-batch-scan) | ✖ Withdrawn |
| CAT-080 | Optional locations | Should | [cat-catalogue.md](cat-catalogue.md#cat-080-optional-locations) | ✅ Implemented |
| CAT-090 | Move | Could | [cat-catalogue.md](cat-catalogue.md#cat-090-move) | ✅ Implemented |
| CAT-100 | Series and volumes | Should | [cat-catalogue.md](cat-catalogue.md#cat-100-series-and-volumes) | ✅ Implemented |
| CAT-120 | Value and condition | Should | [cat-catalogue.md](cat-catalogue.md#cat-120-value-and-condition) | ✅ Implemented |
| EXP-010 | Full JSON export | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-010-full-json-export) | ✅ Implemented |
| EXP-020 | Documented, versioned schema | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-020-documented-versioned-schema) | ✅ Implemented |
| EXP-030 | Personal data options | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-030-personal-data-options) | ✖ Withdrawn |
| EXP-040 | CSV and XLSX | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-040-csv-and-xlsx) | ✅ Implemented |
| EXP-050 | Filtered export | Should | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-050-filtered-export) | ✖ Withdrawn |
| EXP-060 | Export through the API and backup folder | Should | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-060-export-through-the-api-and-backup-folder) | ✖ Withdrawn |
| EXP-070 | Daily checked copy for DSM backups | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-070-daily-checked-copy-for-dsm-backups) | ✅ Implemented |
| EXP-080 | Full backup archive | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-080-full-backup-archive) | ✖ Withdrawn |
| EXP-090 | Restore | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-090-restore) | ◐ Partly |
| EXP-110 | API keys in backups | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-110-api-keys-in-backups) | ✅ Implemented |
| EXP-120 | Import of a SynLibris export | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-120-import-of-a-synlibris-export) | ✅ Implemented |
| EXP-130 | Clear all data | Must | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-130-clear-all-data) | ✅ Implemented |
| EXP-140 | API keys in an export | Should | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-140-api-keys-in-an-export) | ✅ Implemented |
| EXP-150 | Other apps' formats | Should | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-150-other-apps-formats) | ✅ Implemented |
| IMP-010 | Supported formats | Must | [imp-import.md](imp-import.md#imp-010-supported-formats) | ◐ Partly (all exported formats, StoryGraph, Libib, Lubimyczytać, XLSX: 0.1.0-44; LibraryThing, Calibre, CLZ, Discogs, JSON arrays not yet) |
| IMP-020 | Upload, map, preview | Must | [imp-import.md](imp-import.md#imp-020-upload-map-preview) | ✅ Implemented |
| IMP-030 | Dry run | Must | [imp-import.md](imp-import.md#imp-030-dry-run) | ✅ Implemented |
| IMP-040 | Commit and undo | Must | [imp-import.md](imp-import.md#imp-040-commit-and-undo) | ✅ Implemented |
| IMP-050 | Identifier clean-up | Must | [imp-import.md](imp-import.md#imp-050-identifier-clean-up) | ✅ Implemented |
| IMP-060 | Text clean-up | Must | [imp-import.md](imp-import.md#imp-060-text-clean-up) | ✅ Implemented |
| IMP-070 | Asynchronous enrichment within limits | Must | [imp-import.md](imp-import.md#imp-070-asynchronous-enrichment-within-limits) | ✅ Implemented |
| IMP-080 | Verification against catalogues | Must | [imp-import.md](imp-import.md#imp-080-verification-against-catalogues) | ◐ Partly (rest in 1.1) |
| IMP-090 | Restoring national letters (any language) | Must | [imp-import.md](imp-import.md#imp-090-restoring-national-letters-any-language) | ✅ Implemented |
| IMP-100 | Real-data test file stays private | Must | [imp-import.md](imp-import.md#imp-100-real-data-test-file-stays-private) | ✅ Implemented |
| LEND-010 | Friends entered by hand | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-010-friends-entered-by-hand) | ✅ Implemented |
| LEND-020 | Friend page and deletion | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-020-friend-page-and-deletion) | ✅ Implemented |
| LEND-030 | Lend out | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-030-lend-out) | ✅ Implemented |
| LEND-040 | Return | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-040-return) | ✅ Implemented |
| LEND-050 | Borrow in | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-050-borrow-in) | ✅ Implemented |
| LEND-060 | Extend | Should | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-060-extend) | ✅ Implemented |
| LEND-070 | Loans screen | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-070-loans-screen) | ✅ Implemented |
| LEND-080 | Due soon and overdue, in the app only | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-080-due-soon-and-overdue-in-the-app-only) | ✅ Implemented |
| LEND-090 | Prepared reminder text with Copy | Must | [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md#lend-090-prepared-reminder-text-with-copy) | ✅ Implemented |
| LKP-120 | Monthly re-check of hand-entered items | Should | [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md#lkp-120-monthly-re-check-of-hand-entered-items) | Approved |
| NFR-040 | Offline mode | Should | [nfr-platform-and-quality.md](nfr-platform-and-quality.md#nfr-040-offline-mode) | ◐ Partly |
| SHARE-010 | Who creates, what kinds | Must | [share-shared-lists.md](share-shared-lists.md#share-010-who-creates-what-kinds) | ✅ Implemented |
| SHARE-020 | Validity | Must | [share-shared-lists.md](share-shared-lists.md#share-020-validity) | ✅ Implemented |
| SHARE-030 | Presentation defaults with per-share options | Must | [share-shared-lists.md](share-shared-lists.md#share-030-presentation-defaults-with-per-share-options) | ✅ Implemented |
| SHARE-040 | QR code only on the phone | Must | [share-shared-lists.md](share-shared-lists.md#share-040-qr-code-only-on-the-phone) | ✅ Implemented |
| SHARE-045 | Copy link for a wishlist | Must | [share-shared-lists.md](share-shared-lists.md#share-045-copy-link-for-a-wishlist) | ✅ Implemented |
| SHARE-050 | Allow-listed content | Must | [share-shared-lists.md](share-shared-lists.md#share-050-allow-listed-content) | ✅ Implemented |
| SHARE-060 | Share page | Must | [share-shared-lists.md](share-shared-lists.md#share-060-share-page) | ✅ Implemented |
| SHARE-070 | Covers by position | Must | [share-shared-lists.md](share-shared-lists.md#share-070-covers-by-position) | ✅ Implemented |
| SHARE-080 | Separate listener and dedicated port | Must | [share-shared-lists.md](share-shared-lists.md#share-080-separate-listener-and-dedicated-port) | ✅ Implemented |
| SHARE-090 | Link address | Must | [share-shared-lists.md](share-shared-lists.md#share-090-link-address) | ✅ Implemented |
| SHARE-100 | Token and abuse protection | Must | [share-shared-lists.md](share-shared-lists.md#share-100-token-and-abuse-protection) | ✅ Implemented |
| SRCH-060 | Statistics | Should | [srch-search-and-reports.md](srch-search-and-reports.md#srch-060-statistics) | ◐ Partly |
| SRCH-070 | Loan reports | Must | [srch-search-and-reports.md](srch-search-and-reports.md#srch-070-loan-reports) | ✅ Implemented |
| SRCH-080 | Series and duplicates | Should | [srch-search-and-reports.md](srch-search-and-reports.md#srch-080-series-and-duplicates) | Approved |
| SRCH-090 | Data quality report | Must | [srch-search-and-reports.md](srch-search-and-reports.md#srch-090-data-quality-report) | ◐ Partly (rest in 1.1) |
| WEB-020 | Dashboard | Must | [web-web-ui.md](web-web-ui.md#web-020-dashboard) | ◐ Partly (rest in 1.1) |
| WEB-060 | Loans and statistics | Should | [web-web-ui.md](web-web-ui.md#web-060-loans-and-statistics) | ✅ Implemented |
| WEB-065 | Own wishlist page | Should | [web-web-ui.md](web-web-ui.md#web-065-own-wishlist-page) | ✅ Implemented |
| WISH-010 | Own, private wishlist per user | Must | [wish-wishlist.md](wish-wishlist.md#wish-010-own-private-wishlist-per-user) | ✅ Implemented |
| WISH-020 | Gift suggestion text | Should | [wish-wishlist.md](wish-wishlist.md#wish-020-gift-suggestion-text) | ✖ Withdrawn |
| WISH-030 | Reservations | Could | [wish-wishlist.md](wish-wishlist.md#wish-030-reservations) | ✖ Withdrawn |
| WISH-040 | Closing an entry when the person gets the item | Must | [wish-wishlist.md](wish-wishlist.md#wish-040-closing-an-entry-when-the-person-gets-the-item) | ✅ Implemented |
| WISH-050 | Already in the library | Should | [wish-wishlist.md](wish-wishlist.md#wish-050-already-in-the-library) | ✅ Implemented |

## M5 Polish and publish

| ID | Requirement | Priority | Spec | Status |
|---|---|---|---|---|
| EXP-100 | Help with DSM backups | Should | [exp-export-backup-restore.md](exp-export-backup-restore.md#exp-100-help-with-dsm-backups) | ◐ Partly |
| SRCH-100 | Custom reports and list export | Could | [srch-search-and-reports.md](srch-search-and-reports.md#srch-100-custom-reports-and-list-export) | ◐ Partly |
| WEB-070 | Diagnostics | Should | [web-web-ui.md](web-web-ui.md#web-070-diagnostics) | Approved |

## Planned for 1.1

Decided 2026-12-21: these parts of Must requirements are not needed for 1.0.0 and come in 1.1. What 1.0.0 already has of each is in its spec.

- WEB-030: bulk edit of selected items.
- FAM-050: the family activity feed (each item's history is in 1.0.0).
- WEB-020: the rest of the dashboard (the due-soon and overdue card is in 1.0.0).
- IMP-080: the "Review differences" list after an import (bad-ISBN repair and its report are in 1.0.0).
- SRCH-090: data-quality checks for location, hand-entered items with a re-check match, and possibly missing national letters.

## Before the first public release

Checklist for the release build (decided 2026-12-09): debugging is for test builds only.

- [x] NFR-200 debug mode: remove the photo copies (`backend/internal/diag` Recorder, `/api/v1/debug/photos`, Settings → Debug mode tab) or hide the switch in release builds; make sure no `debug-photos/` folder ships or stays on the NAS after upgrade.
- [x] Phone app: drop the debug details in error boxes and the timing line (`Session.debug`), or show them only in debug builds.
- [x] Search the code for `RELEASE:` comments and resolve each one.

Done 2026-12-18: debug mode exists only in test builds (`SYNLIBRIS_TEST_BUILD=yes`); a release build removes the `debug-photos/` folder at start; the app shows debug details only when a test build of the NAS says so.

Total: 173 requirements: 140 Implemented, 15 Partly implemented, 8 Approved (not started), 1 Draft, 9 Withdrawn, as of 2026-12-21.
