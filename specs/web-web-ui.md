# Web UI

**Prefix**: WEB · **Version**: 0.1 · **Status**: Approved · **Design**: [05](../design-docs/05-library-search-and-reports.md#web-ui)

## Scope

The owner's browser interface served by the NAS. Login is in [ACC](acc-accounts-and-pairing.md); imports, exports and backups in [IMP](imp-import.md) and [EXP](exp-export-backup-restore.md).

## Requirements

### WEB-010 Owner-only single-page app
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [05](../design-docs/05-library-search-and-reports.md#web-ui)

The web UI MUST be a static single-page app embedded in the binary, opened from the DSM main menu or `https://<nas>/synlibris/` (Web Station serves the alias on ports 80 and 443; the DSM menu icon opens `http://<nas>/synlibris/`), for the owner only, with no third-party content (CDNs, web fonts, external scripts), a strict CSP and `X-Frame-Options: DENY`.
By default the session cookie is HTTPS-only and a page opened over plain HTTP MUST switch to HTTPS. Settings → Connection MUST offer **Allow plain HTTP at home** (off by default, `web_plain_http`): when on, `GET /api/v1/version` says `web_plain_http: true`, the page stays on HTTP, and a sign-in over HTTP (by `X-Forwarded-Proto`, otherwise the `Origin` header) gets a cookie without the Secure flag under its own name (`synlibris_session_http`, because browsers do not let an HTTP page replace a Secure cookie of the same name left by an HTTPS sign-in), so the owner can use the web UI with no certificate warning, as DSM on port 5000. Features that browsers offer only on HTTPS pages (clipboard, `crypto.randomUUID`) MUST have a fallback. Decided 2026-12-20.
The web UI and the owner API MUST answer only requests from the home network (loopback, private and link-local addresses, as DSM's reverse proxy reports them); any other address gets 403 "available only on your home network". The app port is not limited (APP-015). Decided 2026-12-08.

**Acceptance**
- Given a request to `https://<public address>/synlibris/` from the internet, then it gets 403, also when it carries its own `X-Forwarded-For` or `X-Real-IP` with a private address.
- Given a browser on the home network, then the web UI works as before.
- Given **Allow plain HTTP at home** is off, when the owner opens `http://<nas>/synlibris/`, then the page switches to HTTPS and every session cookie has the Secure flag.
- Given it is on, when the owner opens `http://<nas>/synlibris/` and signs in, then the page stays on HTTP and signing in works, also when the browser still holds a session cookie from an earlier HTTPS sign-in; a sign-in over HTTPS still gets a Secure cookie.

### WEB-020 Dashboard
**Priority**: Must · **Milestone**: M4 · **Status**: Partly implemented (due-soon and overdue card at the top of Library, the start page; the rest not yet; the rest is planned for 1.1) · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#reminders-in-the-app-only-no-cloud)

The start page (Library) MUST show due-soon and overdue loans, "Last good backup", health warnings (sources, disk, backup) and the activity feed.

### WEB-030 Library views and bulk edit
**Priority**: Must · **Milestone**: M1 (views), M5 (bulk edit) · **Status**: Partly implemented (list, filters, sort; no bulk edit; the rest is planned for 1.1) · **Design**: [05](../design-docs/05-library-search-and-reports.md#web-ui)

The web UI MUST offer table and cover-grid views with search and filters, and bulk edit (location, tags, Never expose, status) of selected items.

### WEB-040 Users and devices
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [05](../design-docs/05-library-search-and-reports.md#web-ui)

A Users and devices page MUST cover ACC-040 to ACC-080: accounts, pairing QR codes, paired phones, unpair.

### WEB-050 Settings
**Priority**: Must · **Milestone**: M1 (Sources), M2 (Connection), M4 (others) · **Status**: Partly implemented (connection, sources, region, lending, wishlist, offline, debug; M4 parts open) · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#accounts-keys-and-free-limits)

Settings MUST have sections: **Connection** (app address and port, shared-list port and on/off), **Sources** (on/off, order, today's usage vs budget, keys, Test connection), **Wishlist** (family-wide switch), **Shared lists** (default validity), **Region** ("Most of my collection comes from": a country or Automatic, LKP-020; the library currency for copy values, CAT-120: PLN by default, chosen from a list or typed as any ISO 4217 code), **Locations** (the place labels, CAT-080), **Offline mode**. The web UI also has a **Series** page (CAT-100).

### WEB-060 Loans and statistics
**Priority**: Should · **Milestone**: M4 · **Status**: Implemented (Loans page; Reports page, 0.1.0-45) · **Design**: [05](../design-docs/05-library-search-and-reports.md#web-ui)

The web UI SHOULD show the loans dashboard (with Copy and `mailto:` reminder texts) and statistics and reports (SRCH-060 to SRCH-100).

### WEB-065 Own wishlist page
**Priority**: Should · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#wishlist)

The web UI SHOULD have a **Wishlist** page with the owner's own wishlist (WISH-010): open entries by priority with "Now in the library", edit priority, note, where seen and price, **Add to library**, **Got it**, **Remove**, and the "Got or removed" list with one-tap restore. The Add page SHOULD offer **Add to my wishlist** for a record found in the catalogues. Other people's wishlists are never shown. Sharing a wishlist stays on the phone (SHARE-040, SHARE-045).

### WEB-070 Diagnostics
**Priority**: Should · **Milestone**: M5 · **Status**: Approved · **Design**: [14](../design-docs/14-deployment-dsm-and-android.md#dsm-specific-considerations)

A **Download diagnostics** button SHOULD zip logs, health and versions with personal data removed.

### WEB-080 English and accessibility
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [16](../design-docs/16-quality-testing-and-ci.md#accessibility)

The web UI MUST be in English only, whatever the browser language (decided 2026-12-05), and meet WCAG 2.1 AA basics: keyboard-only use with visible focus, labels for screen readers, contrast, no information by colour alone; CI MUST run an automated accessibility check (axe-core, locally).

### WEB-090 Bootstrap layouts
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [05](../design-docs/05-library-search-and-reports.md#web-ui)

The web UI MUST use Bootstrap (5.x, MIT licence) for layout and components, and every page MUST use Bootstrap-compatible markup (grid, forms, tables, buttons, navbar, alerts), so that pages can be restyled with Bootstrap themes. Bootstrap MUST be bundled into the binary with the app (no CDN, web fonts or external requests, WEB-010); its JavaScript is used only where a component needs it. Decided 2026-12-05.

**Acceptance**
- Given the built web UI, then it loads Bootstrap's stylesheet from the NAS and makes no request to any other host.
- Given a window 375 px wide, then every page is usable without horizontal scrolling.

## Open points

- Front-end framework: Svelte, ADR 0002 accepted 2026-12-08 (styling is Bootstrap, WEB-090).

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
