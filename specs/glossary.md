# Glossary

Terms used in every spec, with one meaning each.

| Term | Meaning |
|---|---|
| **NAS** | The family's Synology NAS running the SynLibris package (`synlibrisd`). The only place where library data is stored. |
| **App** | The SynLibris Android app. An online-only thin client of the NAS. |
| **Web UI** | The browser interface served by the NAS. Owner only. |
| **Share page** | The read-only page a visitor opens from a shared-list QR code. |
| **Owner** | The one account that administers SynLibris (settings, users, imports, exports, backups). Uses the app and the web UI. |
| **Member** | A family member's account. Uses the app only. |
| **Guest** | Withdrawn 2026-12-15: there are no guest accounts. Someone outside the family who borrows is a *friend*. |
| **User** | Owner or member. |
| **Visitor** | An anonymous person who opens a shared list. Not a user. |
| **Friend** | A person entered by hand in SynLibris's own contact list, who borrows from or lends to the family. Not a user. |
| **Item** | A published edition: a book, CD, vinyl record, cassette, film (VHS, VCD, DVD, Blu-ray) or box set, with its metadata. |
| **Copy** | One physical object of an item that the family has, has had, or has borrowed. An item can have several copies. |
| **Box** | An item that holds several parts (discs or volumes) and has its own code; lent, moved and counted as one. |
| **Collection status** | Status of a copy: *in library*, *lent out*, *borrowed*, *former*. |
| **Former** | A copy no longer in the family (sold, given away, lost, discarded, returned to its owner). Kept for history. |
| **Wishlist entry** | A specific item a user wants, on that user's own, private wishlist. Not a copy. |
| **Marks** | A user's own reading status, rating (1–5 hearts) and favourite (star) for an item. |
| **Never expose** | A flag on an item: never shown to visitors or in shared lists. |
| **Location** | Optional place of a copy: room > bookcase > shelf. |
| **Loan** | A copy lent out to a friend (direction *out*) or borrowed in from a friend (direction *in*). |
| **Source** / **provider** | An external catalogue (BN, e-ISBN, DNB, BnF, Open Library, Google Books, MusicBrainz, Cover Art Archive, Discogs, TMDB). |
| **Budget** | The daily number of requests SynLibris allows itself per source, below the source's free limit. |
| **Lookup** | Asking the sources about a code or a text and merging the answers into candidates. |
| **Candidate** | A possible match from a lookup, shown for the user to confirm or pick. |
| **Recognition** | Classifying a photo on the NAS (barcode, printed number, cover/title page) and reading it. |
| **Pairing** | Linking a phone to an account by scanning a QR code from the web UI. Gives the phone a device token. |
| **Share** | A time-limited, read-only link to a filtered list, shown as a QR code. |
| **Job** | A background task on the NAS (enrichment, cover download, re-check, backup), run within the budgets. |
| **History** | The record of every change: who, from which device, when, old and new values. |
| **Folded text** | Lower case, accents removed and letters such as `ł`, `ß`, `ø` replaced by an explicit table; used for search and comparison. |
