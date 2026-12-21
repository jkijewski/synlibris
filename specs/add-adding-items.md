# Adding items

**Prefix**: ADD · **Version**: 0.1 · **Status**: Approved · **Design**: [04](../design-docs/04-adding-items.md), [12](../design-docs/12-c4-l3-components.md#text-recognition-pipeline-recognition-module)

## Scope

How items get into the library from the app: live barcode scanning, one photo recognised on the NAS, catalogue search, and manual entry as the last resort; the scan screen's purposes. Where the data comes from is in [LKP](lkp-metadata-and-covers.md); import of files is in [IMP](imp-import.md).

## Requirements

### Order of ways

### ADD-010 Manual entry is the last resort
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#order-of-ways-to-add-an-item)

The app MUST offer manual entry only on the "Not found" screen, below the other ways (retake photo, change search words). The "Not found" screen MUST list what was tried and which sources were asked. The web Add page (owner only) MUST show an "Add manually" button from the start, below the code look-up and the catalogue search, so the owner does not have to search first to find it (decided 2026-12-20).

**Acceptance**
- Given any add screen in the phone app, then no "Enter by hand" button is visible before a lookup has failed.
- Given the web Add page, then "Add manually" is visible before any look-up and opens an empty form (title, author and media type taken from the search fields when filled).
- Given barcode 5901234… was not found, then the screen shows the code and the sources asked.

### ADD-020 Pre-filled manual entry
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#order-of-ways-to-add-an-item)

The manual form MUST be pre-filled with the scanned code, recognised text and media type; title is the only required field; the app MUST ask for a cover photo; the item MUST be marked "Entered by hand".

**Acceptance**
- Given a failed lookup of an ISBN, when the user opens manual entry, then the ISBN field already holds it.
- Given a hand-entered item, then it appears in the data quality report (SRCH-090) and is re-checked monthly (LKP-120).

### Scan screen

### ADD-030 Purpose switch
**Priority**: Must · **Milestone**: M2 (Add), M4 (others) · **Status**: Implemented (Move since app 0.1.22) · **Design**: [04](../design-docs/04-adding-items.md#scan-screen)

The scan screen MUST have a purpose switch: **Add to library** (default), **Move** (only when locations are used), **Lend**, **Borrowed from someone**, **Wishlist**, **Check in library** (ADD-170); it is one line (a drop-down), so the preview and the photo buttons fit on the screen without scrolling (decided 2026-12-09). Scanning works the same for every purpose; only the action after confirmation differs.

**Acceptance**
- Given no location exists, then **Move** is not shown.
- Given purpose Wishlist, when an item is confirmed, then it becomes a wishlist entry of the user (WISH-010), not a copy.
- Given purpose Lend and three scanned books, then the friend and return date are asked once for all three (LEND-030).

### ADD-040 Live single scan
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#scan-screen)

The app MUST decode EAN-13/ISBN, EAN-8, UPC-A/E and EAN-2/EAN-5 add-ons live from the camera with zxing-cpp, send the code to the NAS, and show a confirmation card (cover, title, author/artist, year, source badges). An already-owned item MUST be flagged on the card.

**Acceptance**
- Given a book the family owns on shelf B3, when it is scanned, then the card says "You already have this, on shelf B3" (or without the shelf if locations are not used).
- Given a former copy, then the card says, for example, "You had this, sold in 2019".

### ADD-050 Batch scan
**Priority**: Must · **Milestone**: M4 · **Status**: Withdrawn (decided 2026-12-15: scanning one item after another with "Scan next" is good enough) · **Design**: [04](../design-docs/04-adding-items.md#scan-screen)

Withdrawn text: the app MUST support continuous scanning with a vibration per code, lookups running on the NAS meanwhile, and a review list at the end to accept, fix or drop each entry. A location, reading status or tags MAY be set once for the whole batch.

### ADD-060 No connection, no scanning
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#scan-screen)

When the NAS is not reachable, the scan screen MUST show "NAS not reachable" with Retry and MUST NOT queue anything on the phone.

**Acceptance**
- Given airplane mode, when the scan screen opens, then it shows "NAS not reachable" and the camera does not scan.

### Photo recognition

### ADD-070 One photo button, no modes
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#one-photo-recognised-automatically)

The app MUST offer one photo button; the photo is downsized to about 2000 px (JPEG quality 85) and sent to `POST /api/v1/recognize` without any mode. Progress MUST be shown in steps (NFR-110).

**Acceptance**
- Given a 4000×3000 photo, then the uploaded file is at most 2000 px on its long side.
- Given the upload, then the request carries no mode or type parameter.

### ADD-080 Automatic classification on the NAS
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [12](../design-docs/12-c4-l3-components.md#text-recognition-pipeline-recognition-module)

The NAS MUST try, in order, and stop at the first result: (1) a barcode in the photo (ZXing); (2) an ISBN, ISSN or catalogue number in the OCR text with a valid check digit, each number once even when printed twice; (3) cover, title page or label: the text lines, the largest lettering (the title) first and the line that looks like a person's name second, then a catalogue search with them (the app starts it at once). When the large lettering is only a person's name (an artist on a CD), the name is the author and the largest other line is the title. Lines without letters (price stickers) are left out. When the book sources find nothing with the title read, the music and film sources are asked too, and then the title without its last or first word (one misread word); records whose title is near the one read (edit distance) come first. Text recognition runs on the NAS with the PaddleOCR models ([ADR 0004](../design-docs/adr/0004-pure-go-ocr-runtime.md)). The response MUST say which kind was found and where on the photo.

**Acceptance**
- Given a photo with a readable barcode, then the kind is `barcode` and no OCR runs.
- Given a copyright page with "ISBN 83-08-00012-6", then the kind is `isbn` and the lookup uses 9788308000120.
- Given a photo with an ISBN whose check digit is wrong, then that number is not returned.
- Given a cover with *Solaris* and *Stanisław Lem*, then the kind is `cover` and candidates are returned.
- Given a CD cover read as "John Lee / Hooker" (large), "BLUES FOR BIG TOTAN" and "44178", then the search asks title "BLUES FOR BIG TOTAN" with artist "John Lee Hooker", the music sources too, and finds "Blues For Big Town" first.
- Given the regression photo set (NFR-150), then the share of correctly classified photos does not fall below the last release.

### ADD-090 Cover and title-page matches need acceptance
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#one-photo-recognised-automatically)

For kind `cover`, the app MUST show a list of candidate editions (cover, title, author, publisher, year, source), best first, and MUST NOT add anything until the user picks one. The user MAY correct the recognised words and search again.

**Acceptance**
- Given kind `cover`, then no item is created without a tap on a candidate.

### ADD-100 Several numbers on one photo
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#reading-isbns-and-other-text-from-a-photo)

When several valid ISBNs are found, the app SHOULD outline each on the photo and let the user tap the right one.

**Acceptance**
- Given a page with paperback and hardback ISBNs, then both are outlined and tappable.

### ADD-110 Nothing recognised
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#one-photo-recognised-automatically)

When nothing usable is recognised, the app MUST say so and suggest the next photo: "Try the back cover or the copyright page" (books), "Try the label or the spine" (records).

**Acceptance**
- Given a blurred photo, then the suggestion is shown and no candidates are listed.

### ADD-120 Photos kept with the item
**Priority**: Should · **Milestone**: M2 · **Status**: Approved · **Design**: [04](../design-docs/04-adding-items.md#one-photo-recognised-automatically)

A front-cover photo SHOULD become the item's cover when none better exists; other photos SHOULD be stored as secondary images. GPS and other EXIF data MUST be removed before storing (NFR-060).

### Search and older items

### ADD-130 Catalogue search by typed words
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#order-of-ways-to-add-an-item)

The app MUST let the user search the sources by ISBN digits, catalogue number, or title and author, and pick an edition from candidates showing year, publisher/label, series, pages or format. When a search with a title and an author (or other words) finds fewer than 5 records, the NAS MUST also search the title alone and add those records, so a wrong author (for example a logo read from a cover) does not hide the book; when that still finds fewer than 5, the NAS MUST identify the book by an open-text search with all the words at Google Books and Open Library, keep only records whose title words were mostly among those words, and ask every catalogue for the title and author of the best one (two-step search, decided 2026-12-09), and also keep records whose author's name was among those words; if that still finds fewer than 5, it MUST also search the author alone. Text that is only a person's name (a cover whose title was not readable) MUST be searched as a title and as an author at once, the reading whose records match listed first. When no library catalogue found anything and another source spells a searched name differently only in accents or national letters ("Sobieszczanski" / "Sobieszczański"), the NAS MUST ask the catalogues again with that spelling. Scanning should need no typing (decided 2026-12-09). Text read from a cover MUST put a person's name printed in the largest lettering (before or after the title, also two names joined by "i", "and", "&", "und" or "et") into Author, not into Title, and MUST drop quotation marks, stray punctuation at the ends and a lone number at the end of the title. Older editions MUST be reachable: the NAS reads BN's title search beyond its first page (BN answers in catalogue order, not by relevance), keeps the records whose title is the searched title, shows the volumes of one edition once, and lists them newest first (decided 2026-12-09).

**Acceptance**
- Given "Solaris Lem 1961", then the candidates include the 1961 Wydawnictwo MON edition from BN.
- Given title "Lalka" and author "Prus", then the candidates include a Polish edition from the 1970s, and no translation or study of it.
- Given title "Lalka" and author "WYDAWNICTWO ZNAK" that no source matches, then the candidates are those of a search for "Lalka" alone, and the tried sources are listed twice, the second time marked "title only".
- Given the cover text "Tomasz Sobieszczanski" alone, then the candidates include BN's records of his books ("Tankowcem na ryby").
- Given the cover text "Chay i Maureen Blyth" / "Nowicjusz na pokładzie", then the candidates include BN's 1974 Wydawnictwo Morskie edition.

### ADD-140 Catalogue-number variants
**Priority**: Must · **Milestone**: M3 · **Status**: Implemented (`lookup.CatNoVariants`, at most 4 forms) · **Design**: [04](../design-docs/04-adding-items.md#books-and-records-from-the-1950s80s)

The NAS MUST try a catalogue number as typed and with spaces and hyphens swapped (`LPP 003`, `LPP-003`, `LPP003`), and ignore a label prefix such as `33` in `33SX 1626` when comparing.

**Acceptance**
- Given `SX1626`, then the BN record stored as `SX 1626` is found.

### Covers

### ADD-150 Cover photo
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#covers)

After a lookup without a cover, or on request, the app MUST ask for a front photo; the NAS MUST crop it, correct perspective and store a 1200 px JPEG and a 300 px thumbnail.

**Acceptance**
- Given an item without a cover, when it is saved, then the app asks "Take a photo of the front?".
- Given a tilted cover photo, then the stored cover is upright and cropped to the cover.

### ADD-155 Choose the improved or the original cover
**Priority**: Should · **Milestone**: M3 · **Status**: Implemented (`media.Straighten`, `POST /api/v1/photos/straighten`) · **Design**: [04](../design-docs/04-adding-items.md#covers)

When a photo is about to become a cover (app cover photo, web "Upload cover"; all media types), the NAS MUST try to find the cover's four edges, correct the perspective and crop the background, and then correct a colour cast (cautiously, from near-neutral bright areas) and the lighting (contrast stretch, brightening a dark photo), without storing anything. When it changed the photo visibly, the app and the web MUST show both pictures, "Improved" (pre-selected) and "As taken", and store only the chosen one. Otherwise the original MUST be stored without asking. No manual corner dragging (decided 2026-12-16; colour and light added the same day).

**Acceptance**
- Given a tilted cover on a table, then "Improved" shows the cover upright without the table.
- Given a dim photo with a yellow cast, then "Improved" is brighter and nearer neutral.
- Given a well-lit photo that the cover fills, then no choice is shown and the photo is stored.

### ADD-157 Reuse the photo taken for the title search
**Priority**: Should · **Milestone**: M3 · **Status**: Implemented (app) · **Design**: [04](../design-docs/04-adding-items.md#covers)

When the photo taken on the scan screen gave no code and led to the title search or to manual entry, and the item is then added without a catalogue cover, the app MUST offer that photo as the cover instead of opening the camera: improved by the NAS as in ADD-155 (both pictures when it changed visibly, otherwise the photo alone), with "Use this photo", "Take a new photo" and "Skip". The photo is kept only in the app's memory and is forgotten after the next scan, a typed search, or once it is used or skipped.

**Acceptance**
- Given a cover photo that found no ISBN, when the book is entered by hand and saved, then the app shows that photo (improved) to accept, not the camera.
- Given that screen, when "Take a new photo" is pressed, then the camera opens as in ADD-150.
- Given a barcode scan with no photo, when the item is added without a cover, then the camera opens as before.

### ADD-160 Scan next
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md)

To add a whole shelf in a row, the item screen opened right after a scan (added, already owned, or after the cover photo) MUST show a "Scan next" button at the bottom right, in thumb reach, that goes straight back to the scanner. Decided 2026-12-08.

**Acceptance**
- Given a book was just added from a scan, when its item screen opens, then a "Scan next" button is at the bottom right and tapping it opens the scanner.
- Given an item opened from the library list, then no "Scan next" button is shown.

### ADD-170 Check in library
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#scan-screen)

With purpose **Check in library** (for example in a bookshop, before buying), a scan, photo or typed code MUST change nothing in the library and MUST show: the family's items with the same code (same edition) or the same title (other editions, volumes) with their state (have, lent out, borrowed, had) and shelf, highlighted as "Already have"; then the editions the catalogues know, each marked "Already have" when the family has that edition; or "Not in your library" when nothing matches. A "Scan next" button MUST return to the scanner in Check mode. The NAS answers `POST /api/v1/check` with codes and a title. Decided 2026-12-09.

**Acceptance**
- Given the family has "Solaris" 1961 (ISBN 9788308049038), when the 1961 barcode is scanned in Check mode, then "Already have" shows Solaris 1961 and nothing is added.
- Given the family has only the 1976 edition, when the 1961 edition is scanned, then the 1976 copy is shown as the same title in another edition and the 1961 row is not marked "Already have".
- Given a book the family does not have, then "Not in your library" is shown.

### ADD-190 Unknown record and film barcodes
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [04](../design-docs/04-adding-items.md#scan-screen)

When no source knows a valid product barcode (not ISBN or ISSN), the NAS MUST say what the company's other barcodes usually are: it asks the sources that can list releases by a GS1 company prefix (the first 7 digits; Discogs) and returns the prefix, the family (music or film) when at least 60 % of the releases agree, and the 3 most frequent labels (`distributor` in the lookup answer, API 1.3). The app MUST then stay on the scan screen with "Barcode … not found. Take a photo of the front cover." (and "mostly films/music" when known); the next photo's text is searched at once with that family chosen, and the barcode is kept for the item the user picks. "Type the title" and "Cancel" stay available. Decided 2026-12-11 (Polish DVDs are in no open database by barcode).

**Acceptance**
- Given the Percy Jackson DVD barcode 5903570154058, which no source knows, then the answer has prefix 5903570 and family `film`, and the app asks for a cover photo.
- Given the cover photo, then a film search with the words read starts without typing, and the item added keeps the barcode.
- Given a prefix whose releases are half CDs and half DVDs, then no family is given.

### ADD-200 Barcode country first
**Priority**: Should · **Milestone**: M2 · **Status**: Implemented · **Design**: [09](../design-docs/09-metadata-and-cover-sources.md)

The first 3 digits of an EAN-13 (not ISBN, ISSN or in-store codes) name the GS1 country of the company, nearly always the market the item was made for. When the app searches by words for an item whose barcode was read (`code` on `GET /api/v1/lookup/search`), the NAS MUST also ask that country's catalogues, MUST order the records whose title is near the one read first and, within that, the records of that country (its catalogues, its language or its country of publication) first, and MUST ask TMDB for titles in that country's language (Polish for 590). The lookup answer's `distributor` carries the country. Decided 2026-12-11.

**Acceptance**
- Given barcode 5903570154058 (590 = Poland) and the cover text "Percy Jackson Morze Potworów", then BN's Polish records come before English ones and TMDB is asked with language pl-PL.
- Given no barcode, then the order is the source order.

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
- 2026-12-20: ADD-157 added; ADD-010 web Add page shows "Add manually" from the start.
