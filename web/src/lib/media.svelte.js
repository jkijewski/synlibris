// Media types and families come from the NAS (GET media-types, CAT-020), so
// a type added on the server needs no change here. The built-in list is the
// answer of this version, used until the NAS has answered.
import { get } from './api.js'

const BUILT_IN = {
  types: [
    ['book', 'Book', 'book'], ['comic', 'Comic', 'book'], ['periodical', 'Periodical', 'book'],
    ['cd', 'CD', 'music'], ['vinyl', 'Vinyl', 'music'], ['cassette', 'Cassette', 'music'],
    ['vhs', 'VHS', 'film'], ['vcd', 'VCD', 'film'], ['dvd', 'DVD', 'film'], ['bluray', 'Blu-ray', 'film'],
    ['box', 'Box set', 'other'], ['game', 'Game', 'other'], ['other', 'Other', 'other'],
  ].map(([name, label, family]) => ({ name, label, family })),
  families: [
    { name: 'book', label: 'Books', not_done: 'Not read', partly: 'Partly read', done: 'Read' },
    { name: 'music', label: 'Music', not_done: 'Not listened', partly: 'Partly listened', done: 'Listened' },
    { name: 'film', label: 'Films', not_done: 'Not watched', partly: 'Partly watched', done: 'Watched' },
    { name: 'other', label: 'Other', not_done: 'Not used', partly: 'Partly used', done: 'Used' },
  ],
}

export const media = $state({ types: BUILT_IN.types, families: BUILT_IN.families })

let loaded = false
export async function loadMedia() {
  if (loaded) return
  loaded = true
  try {
    const r = await get('media-types')
    if (r?.types?.length) {
      media.types = r.types
      media.families = r.families
    }
  } catch {
    loaded = false
  }
}

/** @param {string} name */
export const familyOf = (name) => media.types.find((x) => x.name === name)?.family || ''
/** @param {string} name */
export const mediaLabel = (name) => media.types.find((x) => x.name === name)?.label || name
/** @param {string} fam */
export const familyInfo = (fam) => media.families.find((f) => f.name === fam) || media.families[0]
/** @param {string} fam */
export const typesOf = (fam) => media.types.filter((x) => x.family === fam)

// Identifier kinds: friendly names and a short description (info bubble).
/** @type {Record<string, [string, string]>} */
export const ID_KINDS = {
  isbn13: ['ISBN-13', 'The 13-digit book number printed with the barcode.'],
  isbn10: ['ISBN-10', 'The older 10-digit book number, used until 2007.'],
  ean: ['EAN barcode', 'The 13-digit barcode on records, films and some books.'],
  upc: ['UPC barcode', 'The 12-digit barcode used in North America.'],
  issn: ['ISSN', 'The number of a periodical.'],
  catalogue_no: ['Catalogue no.', 'The publisher\'s or label\'s number printed on the spine or label, e.g. SX 1626. Used to find records and films without a barcode.'],
  bn_id: ['BN record no.', 'Record number in the Biblioteka Narodowa catalogue; used to link to and re-read the record.'],
  dnb_id: ['DNB record no.', 'Record number in the Deutsche Nationalbibliothek catalogue; used to link to the record.'],
  ol_id: ['Open Library ID', 'The edition\'s identifier at Open Library.'],
  discogs_id: ['Discogs release', 'The release number at Discogs; used to link to and re-read the release.'],
  musicbrainz_id: ['MusicBrainz release', 'The release identifier at MusicBrainz; also finds its cover at the Cover Art Archive.'],
  tmdb_id: ['TMDB film', 'The film\'s number at The Movie Database (TMDB).'],
  imdb_id: ['IMDb ID', 'The film\'s identifier at IMDb.'],
}
/** @param {string} k */
export const kindLabel = (k) => ID_KINDS[k]?.[0] || k
/** @param {string} k */
export const kindHelp = (k) => ID_KINDS[k]?.[1] || ''
