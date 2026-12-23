# Shared lists

**Prefix**: SHARE · **Version**: 0.1 · **Status**: Approved · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link), [15](../design-docs/15-security-and-privacy.md#shared-lists-qr-links-for-friends)

## Scope

Showing the family library, or a user's wishlist, to anonymous visitors through a time-limited link served on a dedicated port: as a QR code, and for a wishlist also as a link to copy. Out of scope: router or network configuration, diagnosing why a visitor can't connect, visitors reserving or asking to borrow.

## Requirements

### Creating a share

### SHARE-010 Who creates, what kinds
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link)

Owner and members MUST be able to create a share of kind **library** (family items) or **wishlist** (the creator's own, all open entries; only its owner can share it, from the phone). History records who created it and when.

**Acceptance**
- Given a phone paired to a member, then the Share list action is there when shared lists are on.

### SHARE-020 Validity
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link)

A library share MUST have an expiry chosen from 2 hours, the evening (until 23:59 in the phone's time zone), 1 day or 7 days (the saved default validity, initially the evening, applies with one tap), at most 30 days. A wishlist share, being just a list of wishes, MUST have an expiry of 1, 7, 30 (preselected) or 60 days, at most 60 days (decided 2026-12-15). Every share MUST be revocable at once with Stop sharing.

**Acceptance**
- Given a share created at 20:00 with "the evening", then at 23:59:59 it works and at 00:00 it shows "This list is no longer available".
- Given a wishlist share with 60 days, then it is created; given a library share with 60 days, then it is refused.
- Given a family member's account is removed, then the lists they shared show "This list is no longer available" at once. Unpairing one phone does not end them; the owner can stop them in the web UI.

### SHARE-030 Presentation defaults with per-share options
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link)

For library shares, saved defaults (lent-out items shown as "currently lent" without names; borrowed hidden; former hidden; all media types; covers shown) MUST apply with one tap; an Options link MAY change them for one share without changing the defaults.

**Acceptance**
- Given Options "only vinyl" for one share, then the next share again uses all media types.

### SHARE-040 QR code only on the phone
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link)

The app MUST show the link as a full-screen QR code with expiry time and Stop sharing. A library link MUST NOT be copyable or shareable from the app (a wishlist link: SHARE-045). **Active shares** (phone: Settings → Shared lists; owner also in the web UI) MUST list the user's own shares (owner: all) with expiry and open count.

### SHARE-045 Copy link for a wishlist
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link)

For a wishlist share, the QR screen MUST also offer **Copy link** (decided 2026-12-15), so the person can paste the link into a message to relatives far away. It uses the same single clipboard exception as the loan texts (APP-040); no other app is opened. The NAS returns the link as text for wishlist shares only. The link is the same as in the QR code and uses the same share port (SHARE-080, SHARE-090).

**Acceptance**
- Given a wishlist share, then the answer carries the link and the app shows Copy link; given a library share, then neither.

### Content and page

### SHARE-050 Allow-listed content
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#shared-lists-qr-links-for-friends)

The share JSON MUST be built from an allow-list of fields: title, people, year, publisher/label, media type, format, small cover, and "currently lent" (no name); for wishlists also priority, edition, the wisher's note, the ISBN or EAN, and a "Where to buy" link (a web search for that code, or for title and people when there is none; the visitor's browser opens it, the NAS never calls it; decided 2026-12-15). Where seen, price and dates of wishlist entries never leave the NAS. Never expose items MUST be excluded on the NAS. Covers whose licence class is cached-no-share (Discogs, LKP-150) MUST be replaced by a neutral placeholder. No names of friends, loans with names, notes, prices, locations, ratings, reading status, history or reservations.

**Acceptance**
- Given the leak test (NFR-150), then no field outside the allow-list appears in any share JSON, and no never-expose item appears.

### SHARE-060 Share page
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link)

The page MUST be plain HTML, one small JS file and a stylesheet served by the NAS (no CDNs, fonts, analytics or cookies), load one JSON file generated on request, and search, sort (title, author, year; a wishlist also, and first, by most wanted) and filter by media type in the browser using folded text. A switch next to the search box MUST choose where the search looks: anything (default), title only or author only; the searched words MUST be highlighted in the records found (decided 2026-12-10). Refresh gets the current list; no polling. The page is in English.

**Acceptance**
- Given a search for "wiedzmin" on the page, then no request is sent to the NAS and "Wiedźmin" is found.
- Given the switch set to Title and a search for "sapkowski", then only items with "Sapkowski" in the title are shown, and "Sapkowski" is highlighted in them.
- Given a search for "lodz", then "Łódź" is highlighted in the records found.
- Given 3,000 items, then the JSON is under 1 MB without covers.

### SHARE-070 Covers by position
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [13](../design-docs/13-c4-l4-code-data-model-and-api.md#rest-api-v1-json)

Covers MUST be served as `/s/{token}/c/{n}.jpg` by position in the list; internal IDs MUST NOT appear on the page or in its JSON.

### Network side

### SHARE-080 Separate listener and dedicated port
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#shared-lists-qr-links-for-friends)

Shares MUST be served by a separate listener that knows only `/s/…` routes, reached through one dedicated HTTPS port chosen by the owner (off by default; a DSM reverse-proxy rule from that port to the share listener, which the owner creates once like the app's rule). The listener MUST answer only while at least one share is valid. SynLibris MUST NOT change anything on the router.

**Acceptance**
- Given the share port, when `/api/v1/items` or the web UI is requested, then 404.
- Given no valid share, then every request on the share port gets the "not available" page.

### SHARE-090 Link address
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#sharing-a-list-with-friends-qr-link)

The QR link MUST be `https://<app address>:<share port>/s/<token>`, the same at home and away. If a visitor can't reach it, the share fails; SynLibris MUST NOT diagnose or work around it.

### SHARE-100 Token and abuse protection
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#shared-lists-qr-links-for-friends)

Tokens MUST be 128 random bits (base64url), stored only as a hash. Wrong, expired and revoked tokens, and those of a removed member, MUST get the same short page. Responses MUST carry `X-Robots-Tag: noindex`, `Referrer-Policy: no-referrer` and a strict CSP; requests are rate-limited per IP; only the open count and last-opened time are stored (no IPs).

**Acceptance**
- Given a wrong and an expired token, then both responses are identical.

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
