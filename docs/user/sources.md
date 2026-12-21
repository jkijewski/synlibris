# Catalogues and keys

SynLibris finds details and covers in public catalogues. The NAS asks them, never the phone, and only sends what it is looking for: an ISBN, a barcode, a catalogue number, or a title and author.

## Without any key

| Catalogue | For |
|---|---|
| National libraries: Biblioteka Narodowa and e-ISBN (Poland), DNB (Germany), BnF (France), Library of Congress (USA), BNE (Spain), the Norwegian, Austrian, Swiss, Swedish and Japanese national catalogues | books, and in some countries also records and films with an EAN |
| Open Library | books and covers |
| MusicBrainz with the Cover Art Archive | CDs, vinyl, cassettes and their covers |

The catalogue of the country a book comes from (read from the ISBN or barcode prefix) is asked first. **Settings → Region → Most of my collection comes from** adds your own country's catalogues to every search.

## With your own free key

Some services want each user to register. Keys are entered once by the owner in **Settings → Sources**, kept encrypted on the NAS and never shown again; **Test connection** checks a key with one request.

| Service | Adds | Where to get a key |
|---|---|---|
| Google Books | books, covers up to 1200 px | Google Cloud console: create a project, enable the Books API, create an API key |
| Discogs | records: tracklists, labels, catalogue numbers, covers | discogs.com → Settings → Developers → Generate new token |
| TMDB | films: cast, director, posters | themoviedb.org → Settings → API |
| Hardcover | books, covers | hardcover.app → Settings → API (the token may change while their API is in beta) |
| TheAudioDB | album covers | the free key `123` works for personal use; supporters get their own |
| fanart.tv | album and film covers | fanart.tv → your profile → API key |

## Being gentle with catalogues

Each source has a daily budget below its free limit, answers are cached, and a source that says "too many requests" is left alone for a while. Long runs (import look-ups, Re-check, Fetch missing covers) go slowly on purpose, about one item a minute. The order in **Settings → Sources** decides which source wins when they disagree; **Back to automatic order** undoes your changes.

## Covers and their licences

Each cover remembers where it came from and under which terms, shown on the item's Details page. Covers from Google Books and Discogs are kept only as a cache that is refreshed, as their terms ask, and Discogs covers are never shown in shared lists. Covers you photograph are your own.
