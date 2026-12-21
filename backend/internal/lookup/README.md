# Catalogue and metadata sources

Every source (BN, e-ISBN, DNB, BnF, Open Library, Google Books, the MARC SRU
catalogues, NDL, Discogs, MusicBrainz, TMDB …) is a module that declares what
it can do. Adding a source, or a media type, changes no existing code.

## The interfaces

A source implements `Provider` and at least one capability:

```go
type Provider interface { Info() Info }                                  // what it is
type CodeLookup interface {                                              // ISBN/EAN/UPC/ISSN
	Lookup(ctx, f Fetcher, c Code, key string) ([]Record, error)
}
type CatNoLookup interface {                                             // label catalogue number
	LookupCatNo(ctx, f Fetcher, catno string, key string) ([]Record, error)
}
type Searcher interface {                                                // title/author/year
	Search(ctx, f Fetcher, q SearchQuery, key string) ([]Record, error)
}
type Enricher interface {                                                // adds to a found record
	Enrich(ctx, f Fetcher, r Record, key string) ([]Record, error)
}
```

`Register` refuses a source with no capability. The service asks each source
only for what it implements: a code lookup goes to `CodeLookup` sources, a
catalogue number (ADD-140, `CatNoVariants`) to `CatNoLookup` sources, and
after a hit `Enricher` sources of the same media family add details (TMDB
adds director, cast and poster to a film that BN, DNB or BnF found by EAN).

Media types live in their own module, `internal/mediatype` (type → family:
book, music, film, other). A source says which families it holds in
`Info.Media` (empty = books only); lookups, searches and cover runs skip
sources that do not hold the item's family.

`Info` describes the source to the rest of SynLibris:

| Field | Used by |
|---|---|
| `Name`, `Label` | settings, records, caches, attempts shown to people |
| `Hosts` | outbound allow-list (LKP-110); cover URL → source (`SourceOfURL`) |
| `SharedHosts` | allowed, but not used to name the source (e.g. archive.org mirrors of the Cover Art Archive) |
| `Media` | media families the source holds |
| `NeedsKey`, `TestCode`, `TestQuery`, `DailyLimit` | Settings → Sources: key entry, Test connection (by code, or by search for a source without code lookup), budget (LKP-070, LKP-100) |
| `Timeout` | per-request limit, if longer than the default 5 s |
| `CacheTTL` | shorter response cache where the terms require it (Discogs: 6 h) |
| `Attribution` | the notice the source's terms require, shown with its data (LKP-140) |
| `Leads` | fields where this source wins over the owner's order (TMDB: people, original title, description, genres of films) |
| `OpenText` | step 1 of the two-step cover search (ADD-130) |
| `CoverRank`, `ISBNPrefixes` | cover order per family and "Fetch missing covers" (LKP-130) |
| `Rank` | default place in Settings → Sources before the owner sets an order |

All requests go through the `Fetcher` given to the source: it applies the
cache, the per-source rate limit and daily budget, back-off (also Discogs'
`X-Discogs-Ratelimit-Remaining`) and the allow-list. A source never makes its
own HTTP client.

## Adding a source

1. New file, e.g. `kbnl.go`: a type with `Info()` and the capabilities it has
   (`Lookup`, `LookupCatNo`, `Search`, `Enrich`), parsing into `Record`
   (set `Source`, `Links` to the record page, `CoverURLs` if it has covers;
   fields with no column of their own go in `Details`).
2. Register it from the file's `init`: `func init() { Register(KBNL{}) }`.
3. Optional data, no code: name it in `routing.json` for the ISBN groups or
   countries it should be asked first for, in `music_or_film` (codes that are
   not ISBNs), `search_media` (title search per family) or
   `catalogue_number`; otherwise it is asked when the routed sources find
   nothing, and the owner can move it in Settings → Sources. For covers, add
   its licence note to `catalog/licence.go` and, if its terms allow only a
   cache, its keep time to `covers.CacheOnly`.
4. Test with a recorded response in `testdata/` (no live calls in tests).

## Adding a media type

Add it to a file in `internal/mediatype` (`Register(Type{...})`), in an
existing family or a new one (`RegisterFamily`, with its status words such as
"Not watched"/"Watched"). The web UI and the app read the list from
`GET /api/v1/media-types`.

`TestRegistry` checks that every source has a complete `Info`, that names are
unique, and that `routing.json` names only registered sources.

## Order

Routing (`routing.json`, by ISBN group and the owner's home country) decides
which sources are asked for a code. The owner's order (Settings → Sources,
up/down arrows; `lookup_source_state.position`) decides which of them come
first: whose data wins when sources differ and the order of search results.
Without an owner's order the routing order applies.
