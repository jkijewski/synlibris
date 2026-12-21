# Android app

**Prefix**: APP · **Version**: 0.1 · **Status**: Approved · **Design**: [05](../design-docs/05-library-search-and-reports.md#phone-screens), [11](../design-docs/11-c4-l2-containers.md#phonenas-connection), [12](../design-docs/12-c4-l3-components.md#android-app-components), [15](../design-docs/15-security-and-privacy.md#recommendations-for-the-android-app)

## Scope

Rules that apply to the whole Android app: online only, sharing nothing, permissions, screens, languages, accessibility and feedback while waiting. Feature behaviour is in the feature specs.

## Requirements

### Rules

### APP-010 Online only
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#phonenas-connection)

The app MUST read and write all data through the NAS API at the addresses from its pairing QR code (APP-015), with no local database, change queue or background sync. Without a connection it MUST show "NAS not reachable" with Retry and queue nothing.

**Acceptance**
- Given airplane mode, then every screen shows "NAS not reachable" and no change is stored on the phone.

### APP-015 Local network first, remote only away from home
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#phonenas-connection)

The app MUST talk to the NAS at the local address whenever that answers, and MUST use the remote address only when the local one cannot be reached (away from home); traffic MUST NOT go through the remote port while the phone is on the home network. The app MUST try the local address first (short connect timeout, about 1.5 s) at start, when returning to the foreground and after a request that could not connect (repeating that request once at the other address only when it never reached the NAS), and MUST then stay on the address that answered; while on the remote address it MUST re-check the local one in the background at least every 30 s, without delaying requests. It MUST NOT need a network-state permission for this (APP-050). Settings MUST show which one is in use ("Home network" or "Away from home"). Both addresses use the same pinned certificate (APP-020). Decided 2026-12-05.

**Acceptance**
- Given the phone on the home Wi-Fi, then no request goes to the remote address.
- Given the phone on mobile data with the local address unreachable, then requests go to the remote address and Settings shows "Away from home".
- Given the phone returns home with the app open, then within about 30 s requests go to the local address again.
- Given neither address answers, then the app shows "NAS not reachable" with Retry (APP-010).

### APP-020 Certificate pinning and HTTPS only
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#recommendations-for-the-android-app)

The app MUST use HTTPS only (`usesCleartextTraffic=false`) and accept only the NAS certificate pinned at pairing, or a public-CA certificate for the same name.

**Acceptance**
- Given a proxy with a different certificate, then the app refuses to connect.

### APP-030 Stored on the phone
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#recommendations-for-the-android-app)

The phone MUST store only the device token (Keystore-backed) and a size-capped cover-thumbnail cache, both deleted on unpairing; `allowBackup=false` and empty data-extraction rules.

### APP-040 Shares nothing with other apps
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [12](../design-docs/12-c4-l3-components.md#android-app-components)

The app MUST NOT use a share sheet, intents to other apps (SMS, email, dialler, calendar, browser), content or file providers, widgets or shortcuts that expose data; all components except the launcher activity are `exported=false`. The only clipboard writes are the user-tapped **Copy** on prepared reminder texts and **Copy link** on a shared wishlist (SHARE-045); other text with friends' data is not selectable. CI MUST fail on any other `Intent` to another app or `ClipboardManager` use.

**Acceptance**
- Given the CI lint rule, when a test commit adds `startActivity(Intent(ACTION_SEND…))`, then the build fails.

### APP-050 Permissions
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#android-permissions)

The manifest MUST request only `CAMERA` (asked when the scanner first opens) and `INTERNET`. Picking an existing photo uses the system photo picker.

**Acceptance**
- Given the built APK, then `aapt dump permissions` lists exactly CAMERA and INTERNET.

### APP-060 No Google SDKs, no tracking
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#privacy-principle-no-tracking)

The app MUST NOT include Google Play services, Firebase, ML Kit, analytics, crash reporting or advertising SDKs; barcodes are decoded with zxing-cpp. It MUST run on phones without Google services and be publishable on F-Droid.

### Screens

### APP-070 Screens
**Priority**: Must · **Milestone**: M2 (1–4, 7), M4 (5–6) · **Status**: Implemented · **Design**: [05](../design-docs/05-library-search-and-reports.md#phone-screens)

The app MUST have: (1) Pairing, (2) Library (grid/list, status switch, filters, search while typing), (3) Scan (live scan, photo, purpose switch, a Light button for the flash LED on phones that have one, off by default; decided 2026-12-08), (4) Item detail (metadata, copies, tracklist, history, loans, marks, edit, re-fetch, cover photo), (5) Loans (friends and their pages), (6) Wishlist, (7) Settings (account and phone name, unpair, address in use read-only, "Ask where I put new items" once the family uses places, shared-list defaults). The item detail shows each copy's place, condition and value with an editor for them, the other volumes of its series and a box set's parts (CAT-080..120). The bottom bar MUST hold only Library, Scan and More; More opens Loans, Friends, Wishlist, Settings and later options, and carries the overdue count (decided 2026-12-15). The default loan period is one family-wide setting in the web UI (LEND-030). The app opens on Library, whose top card MUST show due-soon and overdue loans (`GET /api/v1/loans/due`; decided 2026-12-15). Going back from an item to Library MUST return to the same search, filter and scroll position, not to the top of the list (decided 2026-12-16).

### APP-080 API version check
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [11](../design-docs/11-c4-l2-containers.md#phonenas-connection)

On start the app MUST read `GET /api/v1/version` and, if the NAS's API version is not compatible with the one it was built for, show "Please update the app" (or "Please update SynLibris on the NAS") instead of the library.

**Acceptance**
- Given the NAS's oldest supported API version is newer than the app's, then the app shows "Please update the app" and makes no other calls.

### APP-090 Minimum Android version
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [12](../design-docs/12-c4-l3-components.md#android-app-components)

`minSdk` MUST be 26 (Android 8.0); `targetSdk` the newest at release time.

### Languages and accessibility

### APP-100 English user interface
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [12](../design-docs/12-c4-l3-components.md#android-app-components)

All texts MUST be in English, kept in resource files. English is the only user-interface language, whatever the phone's language (decided 2026-12-05). Catalogue data (titles, authors, descriptions) is shown as the catalogue gives it, in any language.

**Acceptance**
- Given a phone set to Polish, then every screen is in English and no Polish text appears outside catalogue data.

### APP-110 Feedback while waiting
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#speed-targets-and-progress-feedback)

Every wait over about 0.5 s MUST show a spinner; photo recognition MUST show steps ("Uploading… Reading text… Searching catalogues…") with Cancel; after 5 s the spinner MUST add that some catalogues answer slowly; a request without an answer for 30 s MUST end with "NAS not reachable" and Retry (30 s and the 5 s hint decided 2026-12-08; the NAS ends a code lookup within 25 s with what it found); a photo sent for recognition waits up to 60 s, because reading text on the NAS takes several seconds ([ADR 0004](../design-docs/adr/0004-pure-go-ocr-runtime.md)).

**Acceptance**
- Given the NAS stops answering during a lookup, then after 30 s the spinner is replaced by "NAS not reachable" and Retry.
- Given a lookup that takes longer than 5 s, then the spinner also says that some catalogues answer slowly.

### APP-120 Screen reader labels
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#accessibility)

Every button and icon MUST have a TalkBack label; covers MUST have the title as description; the scan result MUST be announced.

### APP-125 Tap the cover
**Priority**: Should · **Milestone**: M3 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#covers)

On the item page, tapping the cover MUST show it whole, as wide as the screen, and tapping it again MUST bring back the small one. When the item has no cover, tapping the grey field MUST open the cover photo (editors only) (decided 2026-12-16).

**Acceptance**
- Given an item with a cover, when the cover is tapped, then it is shown full width; when tapped again, then the small cover is back.
- Given an item without a cover, when the grey field is tapped, then the cover photo screen opens.

### APP-130 Text size, contrast, colour
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#accessibility)

The app MUST follow the system font and display size without cutting text, keep WCAG AA contrast in light and dark themes, and never show a status by colour alone. Touch targets MUST be at least 48 dp.

**Acceptance**
- Given the largest system font size, then the item page shows all fields without cut-off text.

### APP-140 Scan feedback
**Priority**: Should · **Milestone**: M2 · **Status**: Approved · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#accessibility)

A read barcode SHOULD give a vibration and a short sound (sound can be switched off).

### APP-150 Accessibility checks
**Priority**: Should · **Milestone**: M2 · **Status**: Approved · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#accessibility)

Compose UI tests SHOULD include accessibility checks, and each release SHOULD be checked with Android Accessibility Scanner.

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
