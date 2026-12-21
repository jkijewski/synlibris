# Metadata lookup and covers

**Prefix**: LKP · **Version**: 0.1 · **Status**: Approved · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md)

## Scope

How the NAS asks external sources about a code or text: normalisation, routing, provider chains, merging, caching, rate limits and daily budgets, the owner's credentials, and covers. Only the NAS talks to sources; the app never does.

## Requirements

### Lookup

### LKP-010 Code normalisation
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#lookup-strategy)

The NAS MUST strip EAN-2/EAN-5 add-ons, validate check digits, and derive ISBN-13, ISBN-10 (for 978), EAN-13 and 12-digit UPC forms; codes MUST be sent without hyphens.

**Acceptance**
- Given `83-08-00012-6`, then the forms are `8308000126` and `9788308000120`.
- Given an ISBN with a wrong check digit, then the lookup returns "invalid code" without calling any source.

### LKP-020 Classification and routing
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#routing-by-isbn-registration-group)

The NAS MUST classify `978/979` as book, `977` as periodical, other EAN/UPC as music or film; books MUST be routed by registration group using the International ISBN Agency range table shipped in the binary: 83 → BN, e-ISBN; 3 → DNB; 2 and 979-10 → BnF; 0, 1, 979-8 and others → Open Library, then Google Books if enabled. Routing only sets the order; other sources are still asked when the first has nothing. The routing table MUST be configuration, not code. SynLibris is for collections anywhere in the world: the owner MUST be able to choose in Settings → Region where most of the collection comes from, from the countries that have national sources in the routing table, or **Automatic** (the default: registration group only); the chosen country's sources are then asked first for books, periodicals and title search. Adding a country with its sources MUST need only a routing-table change (decided 2026-12-05). A product EAN that is not an ISBN (some books carry only a shop EAN) MUST also be routed by its GS1 country prefix (e.g. 590 → BN, 400–440 → DNB, 300–379 → BnF) after the music and film sources, followed by the chosen country's sources; BN is asked with the EAN as printed.

**Acceptance**
- Given 978-3-…, then DNB is asked first.
- Given 978-83-… not found in BN or e-ISBN, then Open Library is asked.
- Given "Most of my collection comes from" set to Poland, then BN and e-ISBN are first for every group; set to Germany, then DNB is first.
- Given "Automatic", then only the registration group sets the order.
- Given a non-ISBN EAN starting 590, then BN is asked after the music and film sources.

### LKP-030 Provider chains
**Priority**: Must · **Milestone**: M1 (books), M3 (music), M3b (films) · **Status**: Implemented (chains in `routing.json`: `music_or_film`, `search_media`, `catalogue_number`; TMDB only enriches films found elsewhere, or by title search) · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#lookup-strategy)

Default chains (configurable per media type):
- Book with a national catalogue for its group (e.g. 978-83 Poland: BN (ISBN-13 then ISBN-10) → e-ISBN; 978-3 → DNB; 978-2 → BnF) → Open Library → Google Books (if key) → the other national catalogues.
- Other book: Open Library → Google Books (if key) → national catalogues.
- Music by barcode: Discogs (`barcode=`, `q=`, `catno=`; if token) → MusicBrainz → DNB → BnF; then BN by the found catalogue number.
- Film by barcode: BN, DNB, BnF by EAN → title found → TMDB (if key) for film details.
- More national and union catalogues, keyless, asked by ISBN (decided 2026-12-05: "all free ones, no key"): Library of Congress (US, 978-0/1 after Open Library), Biblioteca Nacional de España (978-84), Oria (Norway, 978-82), LIBRIS (Sweden, 978-91), Austrian libraries OBV incl. ÖNB and swisscovery (978-3 after DNB), National Diet Library (Japan, 978-4; slow, its own 12 s limit). Each is also a Region choice. Not yet: Netherlands (KB), Italy (SBN), Czechia, Finland (Finna blocks non-browser clients), UK (British Library), Australia (Trove needs a key).
- No barcode: BN, MusicBrainz, Discogs by catalogue number, or search by title and author / artist and title / title and year.

If no source in the routed chain finds the code, the NAS MUST ask every other enabled source before reporting "not found" (decided 2026-12-05).

**Acceptance**
- Given a recorded BN response for a Polish ISBN, then the merged result has BN's title and authors and e-ISBN's description.
- Given the Discogs token is not set, then Discogs is skipped without an error.
- Given a code that none of the routed sources knows but BN does, then BN is asked in the second round and its record is offered.

### LKP-040 Merge with per-field source
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#lookup-strategy)

Each field MUST come from the highest-priority source that has it, and the NAS MUST record the source and time per field (`field_source`). The user MUST be able to re-pull an item from one chosen source. Besides title, people, publisher, year, pages, language, series and description, the merge MUST keep the fuller bibliographic details when a source has them: place of publication, genres (MARC 655), subjects (MARC 650), dimensions (MARC 300 $c or ONIX measures, e.g. "195 × 125 mm"), binding (ONIX product form or the ISBN qualifier, e.g. "oprawa twarda": hardback, paperback, spiral, board book, leaflet), illustrations (MARC 300 $b), original language (MARC 041 $h), printed price (MARC 020 $c or ONIX price), classification (UDC 080, DDC 082), target audience (MARC 521/385), catalogue notes (MARC 500/504), contents (MARC 505) and a link to each source's catalogue record (decided 2026-12-05). A corporate entry for the publisher (relator "Wydawca"/pbl) MUST NOT be listed as a person.

**Acceptance**
- Given an item, then its detail shows the source of title, authors and cover.
- Given a Polish book found in BN and e-ISBN, then the candidate shows genres, size and binding.
- Given "re-fetch from Open Library", then only Open Library is asked, and changed fields are shown before saving.

### LKP-050 Timeouts and streaming
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#lookup-strategy)

Each source call MUST time out after 5 s (a source known to be slow may have its own longer limit, e.g. NDL 12 s); one slow source MUST NOT block the result of the others. Results SHOULD reach the app as each source answers.

**Acceptance**
- Given a source that never answers, then the lookup still returns the other sources' result within 6 s.

### LKP-060 Cache
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#lookup-strategy)

Raw responses MUST be cached (30 days for open sources; Discogs as its terms allow). A repeated lookup within that time MUST NOT call the source.

**Acceptance**
- Given the same ISBN scanned twice within a day, then the source is called once.

### Limits and credentials

### LKP-070 Rate limit and daily budget per source
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#accounts-keys-and-free-limits)

The NAS MUST limit each source to its rate (default 1 request/s; Discogs following `X-Discogs-Ratelimit-Remaining`) and daily budget below its free limit (Google Books 800/day). The owner MAY lower a budget but MUST NOT raise it above the free limit. A source at its budget is skipped for the day.

**Acceptance**
- Given 100 lookups queued for one source, then no two requests to it are less than 1 s apart.
- Given Google Books has used 800 requests today, then it is skipped until midnight, and lookups continue with other sources.

### LKP-080 Back-off on 429 and 503
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [08](../design-docs/08-import-export-backup.md#import)

A source answering 429 or 503 MUST be paused with growing back-off, respecting `Retry-After`.

**Acceptance**
- Given a 429 with `Retry-After: 120`, then the source is not called for 120 s.

### LKP-090 Owner's credentials
**Priority**: Must · **Milestone**: M1 (Google Books), M3 (Discogs), M3b (TMDB) · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#accounts-keys-and-free-limits)

Keys and tokens MUST be entered only by the owner in Settings → Sources (one household account per source), with a how-to and a link to the provider's key page; they MUST be stored encrypted, never returned by the API (only "set, ending …a3f9") and never logged. Keyed sources are off until a key is set. ISBNdb is not offered unless the owner adds a paid key.

**Acceptance**
- Given a token is saved, when the settings are read through the API, then only the last 4 characters are returned.
- Given a member's phone, then sources are visible as active or not, but keys are not.

### LKP-100 Test connection
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#accounts-keys-and-free-limits)

Each source MUST have a Test connection button that makes one request with a known code and reports in plain words: connected (with the found title and remaining limit), key rejected (401/403), limit reached (429, with reset time), or not reachable (timeout). The last result and its time MUST stay visible; the health check MUST repeat a light test once a day.

**Acceptance**
- Given a wrong Discogs token, then the result is "The key was rejected (HTTP 401)…".
- Given a key that stops working, then the next day's health check shows a warning on the dashboard.

### LKP-110 Outbound allow-list
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#privacy-principle-no-tracking)

The NAS's HTTP client MUST reach only the hosts of enabled sources and their cover hosts; cover URLs MUST resolve to public addresses. Anything else is refused and logged. Requests MUST carry only the code or search words, a `User-Agent` with the project page (and the contact from settings where a source requires it), and no cookies.

**Acceptance**
- Given a cover URL pointing to `http://192.168.1.1/`, then it is refused.
- Given offline mode is on (NFR-040), then no outbound request is made.

### LKP-120 Monthly re-check of hand-entered items
**Priority**: Should · **Milestone**: M4 · **Status**: Approved · **Design**: [04](../design-docs/04-adding-items.md#order-of-ways-to-add-an-item)

Once a month the NAS SHOULD look up hand-entered items again as low-priority jobs within budgets, and offer matches for the owner to accept; nothing is overwritten without confirmation.

### Covers

### LKP-130 Cover sources and storage
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#cover-images)

Covers MUST never be shipped with SynLibris (package, repository, app); every installation fetches its own from the sources below, with the owner's own keys where needed. Cover priority MUST be: own photo > e-ISBN > Google Books > Open Library > Hardcover for books; own photo > Discogs > Cover Art Archive > TheAudioDB > fanart.tv for records; own photo > TMDB > fanart.tv for films (decided 2026-12-15). Hardcover, TheAudioDB and fanart.tv need the owner's key or token (LKP-090) and are skipped without one; TheAudioDB is asked at most once every 2.5 seconds (its free key allows 30 requests a minute). The DNB/MVB cover service MUST NOT be used (licensed to libraries only); DNB stays a metadata source. The NAS MUST download the first that works (skipping placeholders, `default=false` for Open Library), extract the picture from e-ISBN PDFs (an embedded JPEG, or Flate-compressed pixels encoded as JPEG; e-ISBN also answers with plain PNG or JPEG files), treat a PDF drawn with text and shapes and holding no picture as "no cover" (the item waits for a photo), and store `covers/ab/cd/<uuid>.jpg` plus a thumbnail, recording the source and a link to the source record. Cover downloads MUST go through the per-source rate limits and budgets of LKP-070; Open Library cover images at most one every 4 seconds (its limit is 100 per 5 minutes per IP, 403 beyond that, which pauses the source as in LKP-080). Google Books and Discogs images MUST only be kept as a cache refreshed as their terms require (Google: cache header; Discogs: 6 hours): the NAS stores the image link and an expiry (Cache-Control max-age, else Expires; no-store or no-cache: the image is not stored; no header: 24 hours), never serves an expired copy, and refreshes it from the source; when the source no longer has the image the cover is deleted and the item is back to "no cover"; when the source does not answer the copy is deleted anyway and asked for again later. Covers MUST be served from the NAS, never hot-linked.

**Acceptance**
- Given an e-ISBN record with a PDF cover, then a JPEG is stored.
- Given an e-ISBN cover PDF that holds no picture, then no cover is stored and the next source is tried.
- Given a CD without a cover whose barcode MusicBrainz knows, and a TheAudioDB key, then "Fetch missing covers" stores TheAudioDB's album cover.
- Given Open Library returns 404, then the next source is tried.
- Given a German book found in DNB, then no cover is requested from portal.dnb.de.
- Given a Google Books cover whose cache time is up and Google answers 404, then the cover file is deleted and the item has no cover.

### LKP-140 Attribution
**Priority**: Must · **Milestone**: M3 · **Status**: Implemented (each source declares its notice; item pages and Settings → Sources show it) · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md)

Data from Discogs, TMDB and Google Books MUST show the attribution their terms require wherever it appears (app, web UI).

### LKP-150 Cover licence notes
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#cover-licence-notes)

Every cover MUST carry licence notes, shown on the item's Details page (web UI tab and app page): source, link to the source record, the image it was downloaded from, fetched date, licence class (own, private, cached, cached-no-share, open, unknown) and a note. The note text MUST come from one table in the server, one entry per source, so a change in a source's terms applies to all its covers. With each cover (library items and wishlist entries) the database MUST also store where it came from and the licence that applied when it was taken: source, record link, image address, fetched date, licence class and note (decided 2026-12-15); the stored note is shown only when the source is no longer known. Exports include these fields. Shared lists MUST replace covers of class cached-no-share (Discogs) with a neutral placeholder. Decided 2026-12-08.

**Acceptance**
- Given a cover from Open Library, then the Details page shows "Cover from Open Library …", the fetched date and a link to the Open Library record.
- Given an own photo, then the note says it is the owner's own photo with no restrictions.
- Given a cover whose source is not recorded, then the class is unknown and the note says so.
- Given a cover fetched from Open Library, then the item's row holds the image address, the fetched date, class "private" and the Open Library note.

### LKP-160 Fetch missing covers
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#fetch-missing-covers-owner-web-ui)

The web UI MUST offer the owner a "Fetch missing covers" run: it looks for covers of all items without one (by ISBN or barcode; sources that complete a found item, such as TMDB, TheAudioDB and fanart.tv, are asked with the item's title and stored identifiers, so films without a barcode are looked up by title), optionally filtered by media type and added date, one item at a time at an owner-set pace (default one item per minute), as a background job that survives restarts. Every request MUST stay within LKP-070; a source whose budget is used up or that is paused MUST be skipped and tried again later. Items with a cover MUST never be touched, except a small cover from a source (long side under 400 px, e.g. Google Books' 128 px preview): the run MUST look for a clearly bigger one (at least a quarter bigger) and keep the small one when there is none; own photos are never replaced (decided 2026-12-16). Google Books covers MUST be asked for at up to 1200 px wide, the preview only as a fallback. The Details page shows a cover's size and marks a small one. Items and sources tried without result MUST be skipped for 30 days unless the owner ticks "Also items checked before". The owner MUST be able to start, pause, resume and cancel; only one run at a time; the screen shows progress, covers found per source, skipped sources and the time left. Decided 2026-12-08.

**Acceptance**
- Given 3 books without a cover and one with an own photo, when a run finishes, then only the 3 were checked and the own photo is unchanged.
- Given a book with a 128 px Google Books cover and an 800 px one at another source, when a run finishes, then the book has the 800 px cover and the old file is gone.
- Given Google Books without a key, then the run shows it as skipped and still tries Open Library.
- Given a paused run, then no item is checked until Resume.
- Given a member, then the run cannot be started.

### LKP-170 Owner's order of sources
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#the-owners-order-of-sources)

Settings → Sources MUST let the owner set the order of sources with up and down arrows, and go back to the automatic order. Routing (LKP-020) still decides which sources a code is asked at; the owner's order MUST decide which of them come first in merging (LKP-040) and in title search results. Sources the owner has not placed come after the placed ones. Each source MUST be a self-registering module behind one interface, so that a new source needs no change to existing code. Decided 2026-12-10.

**Acceptance**
- Given Open Library moved above BN, when a Polish ISBN is looked up, then Open Library's title wins where both have one.
- Given "Back to automatic order", then the routing order applies again.
- Given a new source module, then it appears in Settings → Sources and the allow-list without other code changes.

### LKP-180 Re-check items against the catalogues
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md#re-check-items-against-the-catalogues-owner-web-ui)

The web UI MUST offer the owner a "Re-check" run that looks up items already in the library again (for example when an import or an earlier lookup did not bring everything the catalogues hold). The owner MUST be able to run it over the whole library, over the library list's current filter, or over items selected in the library list. A switch MUST choose the mode: **Fill empty fields only** (append: a field already filled is never changed) or **Overwrite with catalogue data** (every catalogue field the catalogues have a value for takes that value; a field the catalogues lack is never emptied). In both modes the run MUST NOT change the owner's own data: notes, copies (status, location, loans, condition, prices), reading marks, the never-expose flag and the media type; identifiers are only added, never removed; an existing cover or own photo is never replaced, and a missing cover is fetched as for a new item (LKP-130). Items are looked up by ISBN, ISSN or barcode, else (records and films) by catalogue number; items without a code are skipped (LKP-120 covers them). A record whose title and author plainly belong to another work MUST NOT be used (reported "code belongs to another work"). The run MUST be slow and asynchronous: one item at a time at an owner-set pace (default one per minute), as a background job that survives restarts, every request within LKP-070 and the lookup cache (LKP-060); when a source is skipped for now (budget used up, paused after 429/503, not answering) the item MUST be tried again an hour later, at most 3 times, before the run moves on; in overwrite mode an answer MUST NOT be used while a source ahead of the answering one is skipped, until the last try. Start, pause, resume and cancel; one run at a time (also for two Start clicks at once); after a resume only one chain of steps may go on, and a running run whose next step was lost MUST be restarted when its screen is read (also for LKP-160); the screen shows progress, counts per result and the time left, and lists the items changed (with the fields) or not matched. Every change MUST go to the item's history (FAM-040) and record the field's source (LKP-040). Decided 2026-12-12.

**Acceptance**
- Given an item with a publisher and no year, when a re-check in "Fill empty fields only" mode finds both, then only the year is filled.
- Given the same item in "Overwrite" mode, then the publisher takes the catalogue's value, and its notes, copies and own photo are unchanged.
- Given an ISBN whose catalogue record is another work, then nothing is changed and the item is listed as "code belongs to another work".
- Given BN's daily budget is used up, then the item waits an hour and is asked again; after 3 tries the run moves on.
- Given a member, then the run cannot be started.

## Open points

- Google Books cover coverage for Polish books and TMDB matching for films still need the M0 check.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
