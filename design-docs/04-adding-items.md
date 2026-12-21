*SynLibris design · Part II: Functions*

# Adding items: scanning, photos, no-barcode items

This chapter describes how items get into the library. The technical side of text recognition is in [C4 level 3: components](12-c4-l3-components.md).

## Order of ways to add an item

**Decision: typing an item in by hand is the last resort.** The app always tries to get the data from the item itself and from the catalogues first, and offers manual entry only when everything else has failed. Typing is slow, error-prone and gives poorer data (no cover, no catalogue links, no edition details).

| Order | Way | When it is used |
|---|---|---|
| 1 | **Scan the barcode** | The item has an ISBN, EAN or UPC barcode. The usual case for books after about 1990 and for CDs |
| 2 | **One photo, recognised automatically** | The user just photographs the item; the NAS decides what the photo shows (see "One photo, recognised automatically" below): a barcode, a printed ISBN (many books from about 1973–1990 have one but no barcode), or a cover, title page or record label without any number |
| 3 | **Another photo** (title page, back cover, spine, label) | The first photo gave no usable result; the app suggests which side to photograph next |
| 4 | **Search the catalogues** by a few typed words: ISBN digits, catalogue number, or title and author | The photo could not be read, or the user prefers to type a short query. This is still a lookup: the result comes from the catalogues, the user only picks the right edition |
| 5 | **Manual entry** (last resort) | Nothing above found the item. Offered only from a "Not found" screen, never as the first button |

How the last resort works:

- The **"Not found"** screen first shows what was tried ("barcode 5901234…: no match in BN, e-ISBN, Open Library, Discogs") and offers the earlier ways again (retake photo, change the search words). Only below that is **"Enter by hand"**. The owner's web Add page is the exception: it shows **"Add manually"** from the start, below the code look-up and the search (decided 2026-12-20), because the owner often types in items at the desk.
- The form is **pre-filled** with everything already known: the scanned code, text recognised from the photos, and the media type. The user completes only what is missing; title is the one required field.
- A **cover photo** is requested straight away, because a hand-entered item has no other cover.
- The item is marked **"Entered by hand"** and listed in the data quality report ([Library, search, statuses and reports](05-library-search-and-reports.md)). The NAS retries the catalogue lookup for these items once a month, slowly in the background queue (catalogues add records over time, for example BN adding older books), and offers any match for the owner to accept. Nothing is overwritten without confirmation.
- In the owner's web UI, the same order applies; bulk data comes in through import ([Import, export, backup and restore](08-import-export-backup.md)), not by typing.

## Scan screen

At the top of the scan screen a **purpose switch** says what scanned items are for: **Add to library** (default) · **Move** (to a place label, only when places are used, [Library, search, statuses and reports](05-library-search-and-reports.md)) · **Lend** (scan several of my books one after another, then pick the friend and the return date once; [Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md)) · **Borrowed from someone** · **Wishlist** (for example in a shop) · **Check in library** (for example in a bookshop, before buying: do we already have it?). The ways of scanning are the same for every purpose:

   - *Barcode*: scan → lookup → confirmation card (cover, title, author/artist, year, source badges) → Save → the item, with **Scan next** for a whole shelf one item after another. When the family uses places, the item screen offers an optional "Where?" with the last place one tap away. Already-owned items are flagged immediately ("You already have this, on shelf B3"). (A separate batch mode with a review list was dropped, decided 2026-12-15: scanning one after another is good enough.)
   - *No connection*: the scanner shows "NAS not reachable" and does not scan; there is no offline queue on the phone.
   - *Photo*: one still photo of anything on the item (barcode, copyright page, cover, title page, record label or sleeve). There is no mode to choose: the NAS recognises what the photo shows and acts on it, see "One photo, recognised automatically" below.

**Check in library** changes nothing in the library. After a scan, photo or typed code the phone shows the editions the catalogues know for that book, each marked **Already have** when the family has that edition, and above them the family's copies of the same title, including other editions ("You have the 1979 edition, shelf B3"), copies lent out, borrowed or had before. If nothing matches, it says "Not in your library". From there one tap goes back to the scanner, still in Check mode, or adds the scanned edition to the library (to the wishlist once the wishlist exists). Members and the owner can check. Decided 2026-12-09.

## Reading ISBNs and other text from a photo

Many books from about 1973–1990 print an ISBN but no barcode: on the back cover, on the copyright page, or in the printing details on the last page (in Polish books often next to "Nakład … egz.", "Wydanie I", "Printed in Poland"). Older books have no ISBN at all, but the same pages carry the publisher, city, year and edition. Records carry a catalogue number on the label and spine.

**Decision: text recognition runs on the NAS. The phone stays a thin client.** The phone only takes the photo, uploads it, and shows the result. The one exception is live barcode decoding (see below).

*Phone (thin)*

- Camera screen with two buttons: **live scan** (barcodes, decoded on the phone while the camera is pointed) and **photo** (one still picture, recognised on the NAS). No modes to pick.
- Live scan decodes on the phone with **ZXing** (zxing-cpp, open source, Apache 2.0). It reads EAN-13/ISBN, EAN-8, UPC-A/E and the EAN-2/EAN-5 add-ons live from the camera preview, which is what makes scanning a shelf one book after another fast. It adds about 1–2 MB, needs no Google Play services, and makes no network connections. Google ML Kit was rejected for this (see [Security and privacy](15-security-and-privacy.md)).
- The photo is downsized on the phone to about 2000 px on the long side, JPEG quality 85 (about 300–600 KB), sent with `POST /api/v1/recognize` (no mode), and a spinner shows until the NAS answers. Without a connection to the NAS the camera screen shows "NAS not reachable"; nothing is queued on the phone (the app is online only).
- The result screen shows the photo with the found ISBN, or each recognised field, outlined. Tapping a box picks it (for example when a page has several ISBNs), and the user can correct any field.

## One photo, recognised automatically

The user doesn't tell the app what the photo is. The NAS works it out, cheapest and most certain first, and stops at the first step that gives a result:

1. **Barcode in the photo**: the photo is searched for an EAN/ISBN or UPC barcode (on the NAS with gozxing, a pure-Go port of ZXing). A barcode with a valid check digit is used like a live scan.
2. **Printed ISBN** (or ISSN, or a record's catalogue number): text recognition reads the photo and looks for an ISBN with a valid check digit, with or without the `ISBN` label (copyright page, back cover, printing details). If several are found (paperback and hardback editions, a series ISBN), the user taps the right one on the photo.
3. **Cover, title page or label**: no number found, so the recognised text is treated as a cover or title page. The largest text becomes the title candidate, a personal name the author, and smaller lines the publisher, year or catalogue number. The catalogues are searched by title and author (book), artist and title (record), or title and year (film).

The result screen says what was recognised ("Barcode found", "ISBN 978-83-… found on the page", "Read from the cover: *Solaris*, Stanisław Lem") with the found text outlined on the photo.

- For steps 1 and 2 the lookup result is shown on the usual confirmation card.
- For step 3 the app **always asks for acceptance**: it shows a short list of candidate editions (cover, title, author, publisher, year, source), best match first, and the user picks one, corrects the recognised words and searches again, or takes another photo. Nothing is added without the user's choice.
- If nothing usable is recognised (blurred photo, no text), the app says so and suggests what to photograph next: "Try the back cover or the copyright page" for books, "Try the label or the spine" for records.
- The photo is kept: a front cover photo can become the item's cover, other photos are stored as secondary images.

## Books and records from the 1950s–80s

Items from this period mostly have no ISBN and no barcode. Which catalogues know them is covered in [Metadata and cover sources](09-metadata-and-cover-sources.md); the app supports them like this:

1. **The same photo button**: the user photographs the title page (books) or the label/spine (records); with no number on it, text recognition on the NAS ([C4 level 3: components](12-c4-l3-components.md)) proposes title, author, publisher, year or catalogue number. The user corrects these and sends a search.
2. **Catalogue-number normalisation**: try the number as typed and with spaces and hyphens swapped (`LPP 003` / `LPP-003` / `LPP003`), and drop a label prefix such as Columbia's `33` in `33SX 1626` when comparing results. BN only matches the exact spaced form, while Discogs is tolerant.
3. **Candidate picker with edition details**: show year, publisher/label, series, page count or format for each match, because there are often many editions (19 for one Polish album, several printings of *Solaris*).
4. **Cover photo by default** for items from before 1990, with a crop and perspective fix.
5. **A field for the catalogue number** on every record (BN, Discogs and MusicBrainz all index it), shown next to the title for records.

## Covers

Free cover sources are weak for Polish books ([Metadata and cover sources](09-metadata-and-cover-sources.md)), so **the cover photo is a core feature, not a fallback**: after a lookup, if no cover was found or the user prefers their own, the app asks for a photo of the front. The NAS crops it, corrects perspective and stores it.

---
[Index](README.md) · [← Feature overview](03-feature-overview.md) · [Library, search, statuses and reports →](05-library-search-and-reports.md)
