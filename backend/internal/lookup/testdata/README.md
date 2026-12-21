# Recorded provider responses

Tests never call live sources (NFR-150). Files named `<source>_<code>` were recorded once on 2026-12-05 with one request per source.
Files whose JSON has a `_note` field are synthetic, shaped like the provider's documented format (no key or second call was used).

Music and film files were recorded on 2026-12-10 (one request each): `discogs_*` and `musicbrainz_*` for the CD
EAN 5099902894225 (Pink Floyd, Meddle), `dnb_5099902894225.xml`, and `bn_dvd_80027.json` (a Polish DVD found by
its catalogue number "DVD 80027"). `tmdb_*` are synthetic.

Cover sources added 2026-12-16: `theaudiodb_album_1b022e01.json` was recorded with one request (free key "123",
Nirvana, Nevermind). `musicbrainz_release_8900bd3d_rg.json` is the recorded Meddle release with a synthetic
release group added. `fanarttv_*` and `hardcover_*` are synthetic (no key or token was used).

Long free texts written by third parties (the e-ISBN publisher's description, TheAudioDB album descriptions and review,
Discogs release notes and video descriptions, TMDB overviews) were replaced with short placeholders before publishing,
so the repository carries no copyrighted prose. Bibliographic facts (titles, names, numbers) are kept.
