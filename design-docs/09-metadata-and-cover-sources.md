*SynLibris design · Part III: Data sources*

# Metadata and cover sources

All endpoints below were **tested live on 3 December 2026** with real Polish, German, French and English ISBNs and CD/vinyl barcodes, unless a row says otherwise. Response times are single requests from a European cloud server.

The tests confirmed the concern behind this project: the general services know little about Polish books and music, and the national catalogues are much richer. National catalogues therefore come first in the lookup chain, and the general services fill gaps (mainly covers and foreign titles).

## Test results at a glance

| Test item | BN (data.bn.org.pl) | e-ISBN (Polish ISBN agency) | Open Library | MusicBrainz | Discogs | Other national |
|---|---|---|---|---|---|---|
| Polish book, 2021 (PIW, ISBN 978-83-8196-246-9) | ✅ 2 records, full MARC, 0.6 s | ✅ ONIX: title, part no., size, 640 pages, price, publisher's description, table of contents, cover | ❌ not found | – | – | DNB ❌, Wikidata ❌  |
| Polish book, 1994 (ISBN-10 83-08-02534-X) | ✅ only when queried as **ISBN-10**; the ISBN-13 form returns nothing | ❌ (pre-dates the service) | ✅ (ISBN-10 only) | – | – | DNB ❌  |
| German book (978-3-257-22953-0) | – | – | – | – | – | DNB ✅ MARC21 + cover JPEG  |
| French books (2848970766, 9782215133858) | – | – | – | – | – | BnF ✅  |
| English book (978-0-14-032872-1) | – | – | ✅ title, publisher, work, covers | – | – | Library of Congress JSON ❌ (0 hits, 3.7 s)  |
| Polish CD 2003, EMI (EAN 724353375522) | ❌ barcode not stored | – | – | ✅ release, tracklist, catalogue no. | ❌ (has the 2001 and 2011 editions under other barcodes) | –  |
| Polish LP 2023, Warner (EAN 5054197321368) | ❌ barcode; ✅ when searched by catalogue no. or title | – | – | ❌ not found | ✅ via `q=` or `catno=` (not via `barcode=`) | –  |
| Polish independent CD and cassette 2022–23 (catalogue MYSTCD 470, ZOHAR 280-4) | ✅ by catalogue number | – | – | ❌ not found | ✅ by catalogue number | –  |
| Polish LP 1983 (Polton LPP 003, no barcode) | ✅ by catalogue number, with full tracklist | – | – | ✅ by catalogue number | ✅ by catalogue number, plus 18 other editions of the album | –  |
| German CD (EAN 731454963923) | – | – | – | – | – | DNB ✅ (only the 12-digit form, not with leading 0); BnF ✅  |
| Google Books (any ISBN, no key) | – | – | – | – | – | ❌ HTTP 429: the shared keyless quota is used up, so an own API key is mandatory  |

## Polish sources (primary)

**Biblioteka Narodowa: data.bn.org.pl** (tested, recommended as the first source)

- Endpoints: `GET https://data.bn.org.pl/api/institutions/bibs.json?isbnIssn={code}` (BN's own catalogue) and `/api/networks/bibs.json` (the union catalogue of the libraries in BN's network). Also `.xml`, `.marcxml`, `.marc`. Other parameters: `title`, `author`, `publisher`, `publicationYear`, `kind`, `language`, `limit` (max 100), `sinceId` for paging, `boolean=true` for OR/NOT queries. No key, no published rate limit. Typical response 0.5–0.7 s.
- Licence: **CC0 1.0**.
- Content: every record has a flat summary (title, author, publisher, place, year, subject, genre, UDC, national bibliography number) and the **full MARC 21 record** (series, edition, physical description, contents notes 505, translated-from etc.).
- Covers **books and also sound recordings**, because both fall under Polish legal deposit. Music records (`kind` = "nagrania dźwiękowe") include the format (CD 12 cm, LP 33 rpm 30 cm), label, year and often a full tracklist in field 505.
- Lessons from testing that the importer must handle:
  1. `isbnIssn` matches the number exactly as it was catalogued. Books from before 2007 are usually stored as ISBN-10, so query **both** the ISBN-13 and the ISBN-10 form, without hyphens (hyphenated forms return nothing).
  2. The same ISBN can return 2+ records (for example a book record plus an analytic record). Prefer `kind` = "książka" and the record with the most fields.
  3. Music records store the **publisher/catalogue number (MARC 028)**, not the EAN barcode (none of 30 recent CD records had field 024). Major labels' catalogue numbers often look like the barcode split by spaces (`5054 1 973213 6 8`), but searching by the barcode itself returns nothing. Music lookup in BN therefore goes by catalogue number (printed on the spine) or by artist and title.
  4. The `author` and `title` fields are concatenations of several MARC subfields; take clean values from MARC 100/245/700 instead.
- No covers.

**e-ISBN (e-isbn.pl), the Polish ISBN agency run by BN** (tested, recommended as the second Polish source)

- Endpoint: `GET https://e-isbn.pl/IsbnWeb/api.xml?isbn={isbn13}` (13 digits, no hyphens). Other parameters: `prefix` (all titles of a publisher), `dateFrom`/`dateTo` (incremental download), `max` (≤100), `idFrom` paging, `short=1`. No authorisation. Response ~1.3 s. Documentation: `https://e-isbn.pl/IsbnWeb/start/Dokumentacja_API.pdf`.
- Format: **ONIX 3.0** (the book trade standard) as supplied by publishers when they request ISBNs.
- Content (from the test record): title, part number, subtitle, contributors with roles, edition, language, binding (`ProductForm`), dimensions in mm, page count, publication date, publisher, list price, **publisher's description**, **table of contents**, and a **cover image** link.
- In a sample of 100 records from November 2026, 59 had a cover link and 96 had a description.
- Covers are served as a one-page **PDF** (`show_cover.pdf?picture_id=…`), so the server must extract the embedded image (or render the page) and store a JPEG.
- Coverage: titles registered through the service (roughly the last 15 years); older books are not there. New books often appear here before BN finishes cataloguing them.
- Licence: not stated in the documentation; it is a public service of the National Library. Use it for personal cataloguing and attribute it; confirm terms before any public distribution.

**Others considered (not tested)**: NUKAT and KaRo (Polish academic union catalogues; much of this is already reachable through BN's `networks` endpoint), Bibliotece.pl (used by NeverTooManyBooks, but a web page, not an API), lubimyczytac.pl (no public API; scraping not acceptable).

## Other national libraries (for foreign books and music)

| Source | Endpoint (tested) | Result | Licence | Notes |
|---|---|---|---|---|
| **Deutsche Nationalbibliothek (DNB)** | `https://services.dnb.de/sru/dnb?version=1.1&operation=searchRetrieve&query=num%3D{isbn-or-ean}&recordSchema=MARC21-xml` | ✅ German books; ✅ CDs and LPs by **EAN/UPC** (Deutsches Musikarchiv); 0.6–0.8 s | Metadata **CC0** (since 2015) | Try the barcode both with and without the leading 0. The cover service `https://portal.dnb.de/opac/mvb/cover?isbn={isbn}` returned a 376×599 JPEG in the test, but it is licensed to libraries only, so SynLibris does not use it ([Cover images](#cover-images)). Searching by title/artist works too (`tit=… and per=…`). |
| **Bibliothèque nationale de France (BnF)** | `https://catalogue.bnf.fr/api/SRU?version=1.2&operation=searchRetrieve&query=bib.isbn%20all%20%22{isbn}%22&recordSchema=dublincore` (or `unimarcxchange`); music: `bib.ean all "{ean}"` | ✅ French books; ✅ international CDs by EAN | Licence Ouverte (Etalab), free reuse with attribution | Use `all`, not `adj`, for the ISBN index. |
| **Library of Congress** | `www.loc.gov/books/?q={isbn}&fo=json` | ❌ 0 hits for a well-known ISBN, 3.7 s; the SRU server on port 210 was not reachable from the test network | Public domain | Low priority; Open Library covers English books better. |
| **Czech National Library / obalkyknih.cz** | `cache.obalkyknih.cz/api/books` | ❌ refuses requests from unregistered sites ("Unknown referer") | – | Czech cover service for libraries; not available to a home app. |
| **Wikidata** | SPARQL on `P212` (ISBN-13) | ❌ no hit for the Polish test book | CC0 | Too sparse for editions; useful later only to link authors. |
| **KB (Netherlands), British Library** | – | not tested (KB's SRU endpoint is plain HTTP and was not reachable; BL services are still limited after the 2023 cyberattack) | – | Add later only if needed. |

## General book services (gap fillers)

| Source | Access | Limits | Licence / terms | Tested |
|---|---|---|---|---|
| **Open Library** | `https://openlibrary.org/isbn/{isbn}.json`, `search.json`, covers `https://covers.openlibrary.org/b/isbn/{isbn}-L.jpg?default=false` | Metadata API: 1 req/s anonymous, 3 req/s with a `User-Agent` naming the app and a contact. **Covers by ISBN: 100 requests per 5 minutes per IP** (403 beyond that) | Asks for caching, no bulk download or crawling of the covers API; a link back is appreciated | ✅ English book and covers; ❌ 2021 Polish book (404, no cover) |
| **Google Books** | `GET /books/v1/volumes?q=isbn:{isbn}&key=…` | Own API key required (keyless calls get 429); about 1,000 requests/day per project is commonly reported | Google APIs terms | Only the 429 confirmed; with a key it is a good source of covers for foreign books |
| **ISBNdb** | Paid key | From $14.99/month, 5,000 lookups/day (third-party figures) | Commercial | Not tested; optional, user-supplied key |
| Goodreads, Amazon | – | – | Goodreads API retired in 2020; Amazon's API is for Amazon associates only and forbids storing images | Not used; Goodreads CSV import only |

## Music sources

| Source | Access | Limits | Licence / terms | Tested |
|---|---|---|---|---|
| **MusicBrainz** | `GET /ws/2/release?query=barcode:{ean}&fmt=json`; also `catno:"{catalogue no}"`; details `GET /ws/2/release/{mbid}?inc=recordings+artist-credits+labels&fmt=json` | 1 req/s per IP; mandatory `User-Agent: App/version ( contact )`; returns **503 when busy** (seen twice in testing), so retry with back-off | Core data CC0 | ✅ older Polish CD by barcode (with 10-track list) and 1983 LP by catalogue number; ❌ the 2023 Polish CDs (Warner, Mystic, Zoharum) |
| **Cover Art Archive** | `https://coverartarchive.org/release/{mbid}/front-500` | – | Images belong to rights holders | ⚠️ 404 for the Polish CD tested (no art uploaded); connection drops seen |
| **Discogs** | `GET https://api.discogs.com/database/search?barcode={ean}&type=release`, then `q={ean}` and `catno={…}`; header `Authorization: Discogs token=…` | **60 req/min** with token (confirmed by the `X-Discogs-Ratelimit` headers); 0.3–0.5 s per call | Text data CC0; images and marketplace data restricted (personal licence, no long-term caching, attribution "Data provided by Discogs" with a link) | ✅ with a token (HTTP 401 without one). **Best coverage of Polish music** in the tests: found the 2023 Warner LP, both independent 2023 releases, the 1983 LP and the 2025 SACD, and lists 19 editions of one Polish album with their barcodes. Barcodes are not always in the barcode index: the 2023 Warner LP was found only through `q=` or `catno=`, so the client tries all three. |
| **BN** (see 3.2) | by catalogue number or artist+title | – | CC0 | ✅ Polish releases by catalogue number, including those MusicBrainz lacks |
| **DNB, BnF** (see 3.3) | by EAN | – | CC0 / Licence Ouverte | ✅ international releases by EAN |

## Films (VHS, VCD, DVD, Blu-ray)

Physical copies only. Not yet tested live; the M0 spike checks each source with a few requests before it is enabled ([Repository layout and delivery plan](17-repository-and-delivery-plan.md)).

| Source | Access | Limits | Use |
|---|---|---|---|
| **BN** | Same API as books; legal deposit covers audiovisual publications | – | Polish DVD and Blu-ray editions by title or EAN, if stored (verify, as for music) |
| **DNB, BnF** | Same SRU as books, by EAN | – | International DVD and Blu-ray editions by barcode |
| **TMDB** (The Movie Database) | REST API, **free key from the owner's account** (non-commercial use) | About 40–50 requests/s allowed; SynLibris budget 1 request/s | Film details by title and year: original title, director, cast, runtime, posters. It has no barcode search, so it is used after the barcode has given a title, or after a cover photo |
| Open EAN databases (for example UPCitemdb free tier) | Free tier, 100 lookups/day | Budget 80/day | Last resort to turn an unknown barcode into a title; off unless the owner enables it |

How a film is added (same order as books, [Adding items](04-adding-items.md)): barcode → BN, DNB, BnF by EAN → title found → TMDB for film details and poster. Without a barcode or match (most VHS and VCD): photo of the cover or spine, the NAS reads the title, TMDB search by title, the user picks the film. The **edition** (format, region, distributor, language versions, year of release) comes from the catalogue record or the photo; the **film** (director, cast, original title) from TMDB. TMDB requires an attribution notice, shown wherever its data appears.

Games: out of scope for v1 (IGDB or similar later); the data model allows them.

## Accounts, keys and free limits

**Guideline**: SynLibris stays within each source's **free tier and published rate limits**, with a safety margin, so it costs nothing and never gets the family blocked. Where a source needs registration or an API key, **the owner sets up one account for the whole household**; family members never register anywhere or enter keys.

| Source | Account or key | Free limit | SynLibris budget (default) |
|---|---|---|---|
| BN, e-ISBN, DNB, BnF | None | Not published | 1 request/s per catalogue |
| Open Library, Cover Art Archive | None (Open Library asks for a `User-Agent` with a contact; the owner's email or the NAS name is filled in from settings) | 1 req/s anonymous, 3 req/s identified; Open Library **covers by ISBN 100 per 5 min** | 1 request/s; Open Library covers 1 per 4 s (75 per 5 min) |
| MusicBrainz | None (mandatory `User-Agent` with contact, as above) | 1 req/s | 1 request/s, back off on 503 |
| **Discogs** | **Personal access token** from the owner's free Discogs account | 60 req/min | 1 request/s (60/min), following the `X-Discogs-Ratelimit-Remaining` header |
| **Google Books** | **API key** from the owner's Google Cloud project (Books API enabled; no billing needed) | About 1,000 requests/day | 800 requests/day, then lookups wait for the next day |
| **TMDB** (films) | **API key** from the owner's free TMDB account | About 40–50 requests/s | 1 request/s |
| ISBNdb | Paid key only | No free tier | Off; not offered unless the owner explicitly adds a paid key, since it doesn't fit the free-limits guideline |

- Budgets are counted per day on the NAS. When a source reaches its budget, it is skipped and lookups continue with the others; batch jobs (import enrichment, monthly re-checks) pause until the next day. The owner can lower a budget, but not raise it above the free limit.
- The cache ([Lookup strategy](#lookup-strategy)) means a repeated scan costs nothing.

**Setting up credentials (owner, web UI → Settings → Sources)**

One screen lists all sources with an on/off switch, their order, today's usage against the budget, and their status. For a source that needs an account:

1. A short **how-to** with a direct link to the provider's registration or key page (for example Discogs → Settings → Developers → "Generate new token"; Google Cloud Console → enable Books API → create API key), and what to copy.
2. A **paste field** for the key or token. It is stored encrypted on the NAS and never shown again, only "set (ending …a3f9)" ([Security and privacy](15-security-and-privacy.md)). **Replace** and **Remove** buttons.
3. A **Test connection** button, also available for sources without keys. It makes one request with a known test ISBN or barcode and reports in plain words:
   - ✅ "Connected. Found *Solaris* (Wydawnictwo Literackie). 58 of 60 requests per minute left."
   - ❌ "The key was rejected (HTTP 401). Check that it was copied completely."
   - ⚠️ "Daily limit reached (HTTP 429). It resets at 09:00."
   - ❌ "Could not reach api.discogs.com (timeout). Check the NAS's internet connection."
4. The result and time of the last test stay visible on the screen. The **health check** ([C4 level 3](12-c4-l3-components.md)) repeats a light test once a day and shows a warning on the dashboard if a key stops working.

Family members see in the app only which sources are active; they can't see or change keys.

## Lookup strategy

The server, not the phone, talks to the providers. This keeps API keys off the device, shares one cache across all phones, and respects rate limits in one place.

```
scan → normalise code → classify → provider chain (national first) → merge → candidates → user confirms
```

1. **Normalise**: strip EAN-2/EAN-5 add-ons, validate check digits, and derive all forms: ISBN-13, ISBN-10 (for 978- numbers), EAN-13 and 12-digit UPC (with and without leading zero). Never send hyphens.
2. **Classify**: `978…`/`979…` → book; `977…` → periodical (ISSN); any other EAN/UPC → music or film (decided by the source that finds it, or asked). Books are then routed by their ISBN registration group (see "Routing by ISBN registration group" below).
3. **Default chains** (configurable, per media type):
   - Polish book (group 83): **BN** (ISBN-13, then ISBN-10) → **e-ISBN** (description, table of contents, cover) → Open Library (cover fallback) → Google Books (only if switched on with the user's key).
   - Foreign book: the national catalogue for its registration group where one is set up (see the table below) → Open Library → Google Books (only if switched on with the user's key) → ISBNdb (if key).
   - Music/video by barcode: **Discogs** (`barcode=`, then `q=`, then `catno=`) → MusicBrainz → DNB → BnF. If a release is found, also query **BN by its catalogue number** to enrich Polish releases. (Major labels' catalogue numbers in BN are often the barcode split by spaces, for example `50999 9 52971 2 5` = EAN 5099995297125, so Discogs' catalogue number usually leads straight to the BN record.)
   - Music with no barcode (older vinyl) or not found: ask for the **catalogue number** (printed on the spine/label) and query BN, MusicBrainz and Discogs by it; or artist + title search.
4. **Merge**: each field comes from the highest-priority source that has it; a `field_source` record keeps where each value came from so the user can re-pull from another source. Typical result for a Polish book: bibliographic data from BN, description + table of contents + cover from e-ISBN.
5. **Cache**: store raw responses in `lookup_cache` (30 days for CC0/open sources; Discogs restricted content per its terms). A repeat scan costs no API calls.
6. **Rate limiting and resilience**: a token bucket per provider and a daily budget within its free limit (see "Accounts, keys and free limits" above), a background queue for batch scans, and timeouts of 5 s per provider so one slow catalogue never blocks the scan screen. Results stream to the phone as each provider answers.
7. **Not found anywhere**: manual entry, as the last resort, pre-filled with what is known, plus a cover photo; the item is re-checked against the catalogues monthly ([Adding items](04-adding-items.md)).

## Routing by ISBN registration group

An ISBN-13 has five parts: prefix (978 or 979), **registration group**, publisher, title and check digit, for example 978-**83**-240-1234-5. The registration group is assigned to a country or a language area, so it tells the server which national catalogue is most likely to know the book and should be asked first.

| Prefix and group | Area | Asked first |
|---|---|---|
| 978-83 | Poland | BN, then e-ISBN (the Polish ISBN agency, so it only knows group 83) |
| 978-3 | German-speaking (Germany, Austria, Switzerland) | DNB |
| 978-2, 979-10 | French-speaking (France, Belgium, Switzerland, Canada) | BnF |
| 978-0, 978-1, 979-8 | English-speaking (979-8 is the United States) | Open Library |
| any other group | other countries | Open Library, then Google Books if enabled |

Things to keep in mind:

- The group says **where the publisher registered**, not the language of the book or where it was printed. A Polish publisher's English-language book is still 978-83, and a Polish translation published abroad has a foreign group. So the routing only decides the **order** of the chain; if the first catalogue has nothing, the others are still asked.
- Group and publisher parts have **variable length**, so the split (and correct hyphenation for display) needs the official range table of the International ISBN Agency (`RangeMessage.xml`). The server ships a copy in the binary and lets the admin refresh it from the agency's site; nothing is downloaded automatically.
- ISBN-10 numbers have no 978 prefix but the same groups (`83-…` is Polish), so they are converted to ISBN-13 first and routed the same way.
- Books with no ISBN (most Polish books before the late 1980s) have no group; they are searched by title and author, Polish catalogues first (see "Books and records from the 1950s–80s" below).
- The routing table is configuration, not code: adding another national catalogue later (for example the Czech or Slovak national library for group 80) is a new provider adapter plus one table row. Each new source is tested live, at low request rates, before it is enabled by default.
- A user setting "my books are mostly Polish" moves BN and e-ISBN to the top for every group, which helps with imported Polish-language editions.

### The owner's order of sources

Settings → Sources lists the sources with up/down arrows (decided 2026-12-10). Routing still decides **which** sources a code is asked at; the owner's order decides **which of them come first**: the source higher up wins when sources give different values, and its search results are listed first. "Back to automatic order" removes the owner's order. A source added by a later version, which the owner has not placed yet, comes after the placed ones.

### Sources as modules

Each source is one module that declares a description (name, label, hosts, media families it holds, key, test code or test search, free limit, time limit, cache time its terms allow, attribution, fields it leads for, whether it answers free text, its cover rank and the ISBN groups it holds) and the capabilities it has: code lookup (ISBN/EAN/UPC/ISSN), catalogue-number lookup, title search, and enrichment of a record another source found (TMDB adds director, cast and poster to a film found by EAN). Each module registers itself; the allow-list, Settings → Sources, Test connection, budgets, cover order and the fallback to all sources all read the description, and a source is asked only for what it can do and only for media it holds. Media types are a module of their own (type → family: books, music, films, other, each family with its own status words such as "Watched"), served to the web UI and the app, so a new media type is one registration. A new source is a new file and, if wanted, a row in the routing table (ISBN groups, `music_or_film`, `search_media` per family, `catalogue_number`); nothing else changes (`backend/internal/lookup/README.md`).

## Books and records from the 1950s–80s

Items from this period are the hardest case: most have **no ISBN and no barcode**, so the scanner has nothing to read. Tested live on 3 December 2026.

**Why barcodes don't help**

- Polish books rarely carry an ISBN before the late 1980s. In BN's catalogue, the share of Polish book records with an ISBN was 7% (1972), 11% (1975), 10% (1978), 15% (1981), 3% (1984) and 34% (1987 and 1990), in samples of 100 records per year. Some of those books do print an ISBN that the record lacks, but most don't.
- Polish LPs and singles from Polskie Nagrania Muza, Pronit, Polton, Tonpress and others have no EAN barcode. Their identifier is the **catalogue number** on the label and spine: `XL 0576`, `SX 1626`, `SXL 0548`, `N 0458`, `SP-168`, `LPP 003`.

**What each source knows (tests)**

| Test | BN | Discogs | MusicBrainz | Open Library |
|---|---|---|---|---|
| Lem, *Solaris*, 1st ed. 1961 (title + author + year) | ✅ exactly 1 record: Wydawnictwo MON 1961 | – | – | ✅ the work (86 editions, a cover), but not reliably this edition |
| Nienacki, *Pan Samochodzik i templariusze*, 1966 | ✅ 1 record, "Nasza Księgarnia" 1966 | – | – | ⚠️ only 2014/2018 editions |
| Kamiński, *Kamienie na szaniec*, 1957 | ✅ 1 record, "Śląsk" 1957 | – | – | ⚠️ the work exists, no 1957 edition data or cover |
| Muza LP `XL 0524` (1969) | ✅ | ✅ 2 matching pressings | ❌ | – |
| Pronit LP `SX 1626` (1978) | ✅ | ✅ 2 matching pressings | ❌ | – |
| Niemen, *Enigmatic* (Muza 1970, `XL 0576`) | (by catalogue no.) | ✅ 1970 original, 1997 CD, 2009 reissue among 62 hits | ❌ 1970 LP absent (only 1991+ CDs) | – |
| Czerwone Gitary, 1966 singles/EPs | – | ✅ 23 releases (Pronit, Muza) with catalogue numbers | – | – |
| BN by year: Muza 1969, Pronit 1978, all 1965 records | ✅ dozens of records with catalogue numbers, also imported LPs (EMI Electrola, Philips) | | | |

**Conclusion: best source per item type**

| Item | Best source | Second source | Notes |
|---|---|---|---|
| Polish books 1950s–80s | **BN** (title + author, optionally year and publisher) | Open Library (work-level data, occasionally a cover) | BN's catalogue is retro-converted and complete for this period, because of legal deposit. Matching needs the year and publisher from the title page to pick the right edition. |
| Foreign books 1950s–80s | The country's national library (DNB, BnF, LoC) by title/author | Open Library | Same approach; no ISBN before about 1970 anywhere. |
| Polish records (PRL era) | **Discogs** by catalogue number | **BN** by catalogue number | Discogs has the pressing-level detail collectors care about (label variants, matrix numbers, reissues) and photos; BN has authoritative bibliographic data (CC0) and tracklists. Use both. |
| Foreign records 1950s–80s | **Discogs** by catalogue number or artist + title | MusicBrainz | MusicBrainz is good for well-known Western releases, weak for Eastern Bloc ones. |
| Covers | Phone photo | Discogs images (records), Open Library (books, sometimes) | No national library supplies covers for this period. |

There is no better specialised database for this era with a public API. WorldCat requires a library subscription. Antiquarian and auction sites (Antykwariat, Allegro, Lubimyczytać) have no usable public API, and scraping them is not acceptable.

## Cover images

**Principle: covers are never shipped with SynLibris.** The package, the repository and the app contain no cover images, and there is no shared cover server or shared API key. Every installation fetches its own covers from the sources below, with the owner's own keys where a source needs one, and keeps them on its own NAS for the household's private use. Screenshots, documentation and test data use the owner's own photos or public-domain covers only.

Covers are copyrighted works (usually of the publisher or designer). Keeping a copy for the household's catalogue is private use under copyright law (in Poland art. 23 of the copyright act: own personal use, including family and friends). Each source's terms of service still apply on top of that, so the rules below follow the stricter of the two. This is the project's reading of the terms as of 8 December 2026, not legal advice.

Tested on 3 December 2026, at no more than one request per second per service; terms checked on 8 December 2026.

| Source | Covers what | Test result | Format, size | Terms |
|---|---|---|---|---|
| **e-ISBN** (Polish ISBN agency) | Polish books registered there, mostly recent | 59 of 100 records from November 2026 had a cover; 1 of 8 random Polish books from 2015; 3 of 10 books from the owner's library (16 Dec 2026) | The `show_cover.pdf` link answers with a plain PNG or JPEG, or a one-page PDF (about 75 KB). The NAS extracts the picture from a PDF (JPEG, or Flate pixels encoded as JPEG). Some PDFs are drawn with text and shapes and hold no picture (1 of the 3 tested): SynLibris has no PDF renderer, so such an item waits for a photo | Supplied by publishers; no licence published. Kept for private use; confirmation from BN requested before relying on it further |
| **Open Library Covers** `covers.openlibrary.org/b/isbn/{isbn}-L.jpg?default=false` | International books, community uploads | English test book ✔; **3 of 8** random Polish books from 2015; the 2021 Polish test book ✘ | JPEG, about 370×500 for `-L` | Free, no key. **100 requests per 5 minutes per IP** for ISBN lookups; no bulk download or crawling; copyright stays with the rights holder; link back appreciated |
| **Google Books** `volumeInfo.imageLinks` | Large international coverage, many Polish publishers | Not tested: needs an API key (keyless calls return 429) | JPEG thumbnails, up to about 1280 px with `zoom` | Owner's key. Google APIs terms §5e: no permanent copies, no caching longer than the cache header allows; "powered by Google" and a link to the book shown with the result |
| **Discogs** release `images` | Records, including Polish and PRL-era pressings | Polish 2023 CD ✔ (2 images, front and back, 600 px) | JPEG, usually 600 px | Owner's token. Restricted data: personal, non-commercial licence; never shown more than 6 hours older than Discogs; not stored longer than needed; not passed to third parties; "Data provided by Discogs" with a link |
| **Cover Art Archive** `coverartarchive.org/release/{mbid}/front-500` | Records in MusicBrainz | Polish 2003 CD ✘ (no art uploaded) | JPEG 250/500/1200 px | Free, no key, no published limit; images belong to the rights holders |
| **TMDB** posters | Films | Not tested yet (M0) | JPEG, several sizes | Owner's free key, non-commercial use; TMDB logo and notice in About; TMDB does not own the images; cache "for reasonable periods" |
| **Hardcover** `api.hardcover.app/v1/graphql`, editions by ISBN | Books, mostly English-language, community uploads | Not tested live (needs the owner's token); recorded-format test only | JPEG/PNG, edition cover only (the book's cover may show another edition, so it is not used) | Owner's free token (expires; reset possible while the API is in beta). Free plan 60 requests per minute, 5,000 a day; SynLibris 1 per second, 1,000 a day. No licence for images (user uploads): class `private`. No LLM training on the data; no other people's reading data |
| **TheAudioDB** `theaudiodb.com/api/v1/json/{key}/album-mb.php?i={release group}` | Records, album covers per MusicBrainz release group | Nirvana, Nevermind ✔ with the free key "123" (16 Dec 2026) | JPEG, about 700 px | Key "123" free for personal use, 30 requests per minute (SynLibris: one every 2.5 s); supporters get their own key. Community uploads: class `private` |
| **fanart.tv** `webservice.fanart.tv/v3/music/albums/{release group}`, `/v3/movies/{tmdb id}` | Album covers of records, film posters | Not tested live (needs the owner's key); recorded-format test only | JPEG/PNG, often 1000 px | Owner's free key (project key). No limit published; SynLibris 1 per second. Community uploads: class `private`. Films need the TMDB id, so it is asked after TMDB |
| BN, BnF, LoC | – | No cover images in their APIs | – | – |

**Not used**

| Source | Why |
|---|---|
| **DNB / MVB** `portal.dnb.de/opac/mvb/cover` | Licensed to **libraries only** (agreement of the German Library Association with VG Bild-Kunst); other re-use has to be arranged with VLB. It also had 0 of 8 Polish books. DNB stays a **metadata** source |
| Amazon Product Advertising API | Associates only; images may not be stored at all |
| Apple Search API (iTunes) | Artwork may only be used to promote the Apple store |
| Goodreads, LibraryThing | Goodreads' API was retired in 2020; LibraryThing no longer offers covers |
| obalkyknih.cz | Czech cover service for registered libraries only |
| Bookshops, Lubimyczytać, Allegro | No public API; scraping breaks their terms (and EU database rights) |
| ISBNdb, Bowker, Nielsen, Syndetics | Paid commercial licences; ISBNdb stays an optional paid key, off by default |

**Candidates for later**: Polona and Wikimedia Commons for public-domain covers of old books, with each file's own licence. Not built (16 Dec 2026): Polona has no documented public API (its site's internal API would be scraping), and Wikidata finds no edition with a cover image by ISBN (0 hits even for a well-known Penguin ISBN; ISBNs are stored hyphenated) and throttles anonymous clients. OMDb posters (paying patrons only), Spotify and Deezer (artwork only to promote their own service) are not used.

**Conclusions**

- **Polish books have no reliable public cover source.** For recent books, e-ISBN and Open Library together cover a minority (3 of 8 in the sample). Google Books with a key is the most promising third source and must be tested in M0. **For books from before about 2010, the phone photo is the main cover source.**
- **Records are well covered by Discogs**, with Cover Art Archive as a free fallback.
- **The phone photo is therefore a core feature, not a fallback.** After a lookup, if no cover was found or the user prefers their own, the app asks for a photo of the front. The NAS crops it, corrects perspective, and stores a 1200 px JPEG plus a 300 px thumbnail.

**Cover handling on the NAS**

1. Lookups return candidate cover URLs in priority order: own photo > e-ISBN > Google Books > Open Library > Hardcover for books; own photo > Discogs > Cover Art Archive > TheAudioDB > fanart.tv for records; own photo > TMDB > fanart.tv for films. TheAudioDB and fanart.tv complete a record or film another source found: they look up its MusicBrainz release group (from the MusicBrainz release, or the barcode at MusicBrainz) or its TMDB id.
2. The NAS downloads the first that works (using `default=false` or checking for placeholder images), converts it to JPEG (and extracts the image from e-ISBN PDFs), and keeps it as `covers/ab/cd/<uuid>.jpg` with a thumbnail. Covers are stored locally so the library works without internet and the sources are not asked again. The `field_source` record notes where each cover came from, and the cover gets its **licence notes** (below).
3. **Covers kept only as a cache**: Discogs and Google Books images. The NAS stores the source URL and attribution and keeps the image in a cache that follows the source's rules: a Discogs image older than 6 hours is fetched again before it is shown, and a Google Books image is kept no longer than its cache header allows and then fetched again. If the source no longer has it, the cover goes back to "missing". These refreshes go through the normal rate limits and budgets. The user can replace such a cover with their own photo at any time, which is then stored normally.
4. A "missing covers" report ([Library, search, statuses and reports](05-library-search-and-reports.md)) lists items without a cover, for a later photo session.
5. Cover downloads go through the same per-service rate limiter as lookups (1 per second per service; Open Library covers 1 per 4 seconds), so a batch of 100 books never sends a burst.

### Cover licence notes

Every cover carries **cover licence notes**, shown on the item's **Details** page (web UI tab and app page), under the cover attributes. They say where the cover came from, when, and what restrictions apply to that particular cover, so nobody has to remember the terms of each source.

Stored per cover (see [C4 level 4](13-c4-l4-code-data-model-and-api.md)), for library items and wishlist entries: source, link to the source record, the image address it was downloaded from, fetched date, and the licence class and note that applied when it was taken (decided 16 Dec 2026). The note shown comes from a table in the server (one entry per source), so a change in a source's terms is one update, applied to all its covers; the stored note is the record of what applied at the time, and is shown only for a source the server no longer knows. Exports carry all of it.

| Source | Licence class | Note shown on the Details page |
|---|---|---|
| Own photo (phone or upload) | `own` | Your own photo. Private use; no restrictions from any source. |
| e-ISBN | `private` | Cover supplied by the publisher through the Polish ISBN agency (Biblioteka Narodowa), e-isbn.pl. No licence published; private use only. |
| Open Library | `private` | Cover from Open Library (Internet Archive), uploaded by its community. Copyright stays with the rights holder; private use. Link to the Open Library record. |
| Cover Art Archive | `private` | Cover from the Cover Art Archive (MusicBrainz). Copyright stays with the rights holder; private use. |
| Google Books | `cached` | Cover from Google Books ("powered by Google", link to the book). Kept only as a cache under Google's terms; refreshed automatically; private use. |
| Discogs | `cached-no-share` | Image: Data provided by Discogs (link to the release). Personal, non-commercial use; refreshed at least every 6 hours; never included in shared lists. SynLibris is not affiliated with Discogs. |
| TMDB | `private` | Poster from TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB. Private use. |
| Hardcover | `private` | Cover from Hardcover (hardcover.app), uploaded by its community. No licence is given for the image; copyright stays with the rights holder. Private use. |
| fanart.tv | `private` | Artwork from fanart.tv, uploaded by its community. Copyright stays with the rights holder (label, studio or artist); private use. |
| TheAudioDB | `private` | Album cover from TheAudioDB (theaudiodb.com), uploaded by its community. Copyright stays with the rights holder; private use. |
| Public domain or free licence (later: Polona, Wikimedia Commons) | `open` | Licence and author as given by the source (for example "Public domain, Polona"). |
| Imported (for example from a My Library backup) | `unknown` | Imported cover; origin unknown. Private use; replace it with a photo or a catalogue cover if in doubt. |

Effects of the licence class:

- **Shared lists** ([Lending, borrowing and wishlist](06-lending-borrowing-wishlist.md)) show covers of classes `own`, `private`, `cached` and `open`, with the attribution line where the source requires one. Covers of class `cached-no-share` (Discogs) are replaced by a neutral placeholder.
- **Exports** (JSON, CSV, XLSX) include the licence notes with each item; the full backup keeps them with the covers. The owner remains responsible for what they do with exported covers.
- Attribution text (Google, Discogs, TMDB) is shown wherever that cover appears large (Details page, web item view), and in **About** for all active sources.

### Fetch missing covers (owner, web UI)

A separate administrator function in the web UI (**Covers → Fetch missing covers**) looks for covers for all items that have none. It is meant to run for a long time in the background, slowly, so it never stresses a source.

- **Scope**: items without a cover; optional filters for media type and "added before/after". Items with a cover are never touched, so an own photo or a chosen cover is never replaced. An option **Also items checked before** includes items for which an earlier run found nothing (by default they are skipped for 30 days).
- **Pace**: one item at a time, at a slow, owner-set pace (default **one item per minute**, about 1,400 per day at most), as a low-priority job behind normal scans and lookups. Every request still goes through the per-source rate limits and daily budgets; when a source's budget is used up, that source is skipped and the job carries on with the others or waits for the next day.
- **Per item**: tries the cover chain for the item's media type (step 1 above, without the own photo), skipping sources already tried for that item within 30 days. A found cover is stored with its licence notes; if nothing is found, the item gets `cover_checked_at` and the list of sources tried.
- **Control**: start, pause, resume and cancel; it survives restarts of the package (job queue in SQLite). The screen shows progress ("Covers: 112 of 840 checked, 37 found, Google Books paused until tomorrow") and an estimate of the time left. Only one run at a time.
- **At the end**: a summary (checked, found per source, still missing) with a link to the "missing covers" report for a photo session.
- The monthly re-check of hand-entered items ([Adding items](04-adding-items.md)) stays separate; it also fills a missing cover when it finds one.

### Re-check items against the catalogues (owner, web UI)

**Re-check** in the web UI looks up items that are already in the library again, for example when an import brought only part of what the catalogues know (LKP-180, decided on 12 December 2026).

- **Which items**: the whole library, the library list's current filter (**Re-check this list**), or items ticked in the list (**Re-check selected**). The items are fixed when the run starts.
- **Mode**: **Fill empty fields only** adds what the catalogues have and the item lacks; **Overwrite with catalogue data** lets every catalogue field with a value replace the item's, also where the owner corrected it. A field the catalogues lack is never emptied. Notes, copies (location, loans, condition, prices), reading marks, never-expose and the media type are not catalogue data and are never touched; identifiers are only added; an existing cover or own photo is never replaced, a missing one is fetched.
- **Lookup**: by ISBN, ISSN or barcode, else by catalogue number (records, films), through the normal routing, merge, cache, rate limits and daily budgets. Items without a code are skipped (the monthly re-check handles hand-entered items). A record of another work (title and author do not fit) is not used and is listed.
- **Pace**: one item at a time at the owner's pace (default one a minute), as a job that survives restarts. A source skipped for now makes the item wait an hour (at most three times); in overwrite mode an answer is not used while a source ahead of it was skipped, so a lower-priority source does not overwrite with less.
- **Control and result**: start, pause, resume, cancel; one run at a time; counts per result, the time left, and a list of changed items with their fields. Every change is in the item's history and can be undone there.

---
[Index](README.md) · [← Import, export, backup and restore](08-import-export-backup.md) · [C4 level 1: system context →](10-c4-l1-system-context.md)
