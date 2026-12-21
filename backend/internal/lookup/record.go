package lookup

import (
	"context"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// Person is a contributor found at a source.
type Person struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// Track is one track of a record (CAT-020): disc number (1 when there is
// one), position as printed ("A1", "3"), title, length ("5:55") and the
// artist when it differs from the record's.
type Track struct {
	Disc     int    `json:"disc,omitempty"`
	Position string `json:"position,omitempty"`
	Title    string `json:"title"`
	Length   string `json:"length,omitempty"`
	Artist   string `json:"artist,omitempty"`
}

// Record is what one source knows about an edition.
type Record struct {
	Source        string   `json:"source"`
	SourceID      string   `json:"source_id,omitempty"`
	MediaType     string   `json:"media_type,omitempty"`
	Title         string   `json:"title,omitempty"`
	Subtitle      string   `json:"subtitle,omitempty"`
	OriginalTitle string   `json:"original_title,omitempty"`
	People        []Person `json:"people,omitempty"`
	Publisher     string   `json:"publisher,omitempty"`
	Place         string   `json:"place,omitempty"`
	Year          int      `json:"year,omitempty"`
	Language      string   `json:"language,omitempty"`
	Edition       string   `json:"edition,omitempty"`
	Pages         int      `json:"pages,omitempty"`
	Description   string   `json:"description,omitempty"`
	Series        string   `json:"series,omitempty"`
	SeriesNumber  string   `json:"series_number,omitempty"`
	Subjects      []string `json:"subjects,omitempty"`
	Genres        []string `json:"genres,omitempty"`     // genre/form terms, e.g. "Poradnik" (MARC 655)
	Dimensions    string   `json:"dimensions,omitempty"` // as the source gives it: "24 cm" or "195 × 125 mm"
	Binding       string   `json:"binding,omitempty"`    // hardback, paperback, spiral, board (ONIX ProductForm)
	// Details page: fuller catalogue data
	Illustrations    string            `json:"illustrations,omitempty"`     // "photographs, maps" (MARC 300 $b)
	OriginalLanguage string            `json:"original_language,omitempty"` // translated from (MARC 041 $h)
	Price            string            `json:"price,omitempty"`             // as printed: "zł 92", "49.00 PLN"
	Classification   []string          `json:"classification,omitempty"`    // "UDC 821.162.1-3", "DDC 797.124"
	Audience         string            `json:"audience,omitempty"`          // target audience / age group
	Notes            []string          `json:"catalogue_notes,omitempty"`   // catalogue notes (MARC 500, 504)
	Contents         []string          `json:"contents,omitempty"`          // table of contents (MARC 505)
	Links            map[string]string `json:"links,omitempty"`             // source -> catalogue record page
	Identifiers      map[string]string `json:"identifiers,omitempty"`
	CoverURLs        []string          `json:"cover_urls,omitempty"`
	// Music and films (CAT-020, M3/M3b). The catalogue number is
	// Identifiers["catalogue_no"]; source ids are "discogs_id",
	// "musicbrainz_id", "tmdb_id".
	Format            string   `json:"format,omitempty"`  // as the source gives it: "CD, Album, Remastered", "2 × Vinyl, LP"
	Runtime           int      `json:"runtime,omitempty"` // minutes
	Tracks            []Track  `json:"tracks,omitempty"`
	Country           string   `json:"country,omitempty"`            // country of release
	Region            string   `json:"region,omitempty"`             // DVD/Blu-ray region code
	AudioLanguages    []string `json:"audio_languages,omitempty"`    // films: sound tracks
	SubtitleLanguages []string `json:"subtitle_languages,omitempty"` // films: subtitles
	AgeRating         string   `json:"age_rating,omitempty"`
	// Details is the item's "extra" object built from the fields above
	// (Details()); filled in answers so that the web UI and the app copy it
	// to a new item as it is, without knowing each field.
	Details map[string]any `json:"details,omitempty"`

	group string // MusicBrainz release group (MusicBrainzGroup); not stored
}

// Family is the media family of the record's type ("" when not known).
func (r Record) Family() mediatype.Family { return mediatype.FamilyOf(r.MediaType) }

// DetailKeys are the keys of item.extra that come from a lookup (CAT-010,
// LKP-040, CAT-020).
var DetailKeys = []string{"place", "genres", "subjects", "dimensions", "binding", "illustrations", "original_language", "price",
	"classification", "audience", "catalogue_notes", "contents", "links", "tracks", "country", "region", "audio_languages",
	"subtitle_languages", "age_rating"}

// ExtraDetails returns the item.extra values of the record: only filled ones.
func (r Record) ExtraDetails() map[string]any {
	out := map[string]any{}
	put := func(k string, v any, ok bool) {
		if ok {
			out[k] = v
		}
	}
	put("place", r.Place, r.Place != "")
	put("genres", r.Genres, len(r.Genres) > 0)
	put("subjects", r.Subjects, len(r.Subjects) > 0)
	put("dimensions", r.Dimensions, r.Dimensions != "")
	put("binding", r.Binding, r.Binding != "")
	put("illustrations", r.Illustrations, r.Illustrations != "")
	put("original_language", r.OriginalLanguage, r.OriginalLanguage != "")
	put("price", r.Price, r.Price != "")
	put("classification", r.Classification, len(r.Classification) > 0)
	put("audience", r.Audience, r.Audience != "")
	put("catalogue_notes", r.Notes, len(r.Notes) > 0)
	put("contents", r.Contents, len(r.Contents) > 0)
	put("links", r.Links, len(r.Links) > 0)
	put("tracks", r.Tracks, len(r.Tracks) > 0)
	put("country", r.Country, r.Country != "")
	put("region", r.Region, r.Region != "")
	put("audio_languages", r.AudioLanguages, len(r.AudioLanguages) > 0)
	put("subtitle_languages", r.SubtitleLanguages, len(r.SubtitleLanguages) > 0)
	put("age_rating", r.AgeRating, r.AgeRating != "")
	return out
}

// lead lets r's values win in the given fields (Info.Leads).
func (m *Merged) lead(r Record, fields []string) {
	for _, f := range fields {
		ok := false
		switch f {
		case "people":
			if ok = len(r.People) > 0; ok {
				m.People = r.People
			}
		case "original_title":
			if ok = r.OriginalTitle != ""; ok {
				m.OriginalTitle = r.OriginalTitle
			}
		case "description":
			if ok = r.Description != ""; ok {
				m.Description = r.Description
			}
		case "genres":
			if ok = len(r.Genres) > 0; ok {
				m.Genres = r.Genres
			}
		case "runtime":
			if ok = r.Runtime > 0; ok {
				m.Runtime = r.Runtime
			}
		}
		if ok {
			m.FieldSources[f] = r.Source
		}
	}
}

// withDetails fills Details of each record (answers to the clients).
func withDetails(recs []Record) []Record {
	for i := range recs {
		recs[i].Details = recs[i].ExtraDetails()
	}
	return recs
}

// Fetcher performs a GET for a provider, with caching, rate limits, budgets,
// back-off and the outbound allow-list applied (LKP-060..080, LKP-110).
type Fetcher interface {
	Get(ctx context.Context, source, url string, header map[string]string) (status int, body []byte, err error)
}

// Poster is a Fetcher that can also send a POST body, for sources whose API
// is GraphQL (Hardcover). HTTPFetcher implements it.
type Poster interface {
	Post(ctx context.Context, source, url string, header map[string]string, body []byte) (status int, out []byte, err error)
}

// Provider is one catalogue or metadata source (design: MetadataProvider
// port). A source is one type with Info, registered with Register from its
// own file's init, plus the capabilities it has, each an interface of its
// own: CodeLookup (ISBN, ISSN, EAN, UPC), CatNoLookup (catalogue number of a
// record or film), Searcher (title/author) and Enricher (adds to a candidate
// found elsewhere, e.g. film details by title). Nothing else needs changing
// (see README.md in this package). Info.Media says which media families the
// source holds; the routing table may name it for some ISBN groups or media;
// without that it is still asked when the routed sources find nothing, and
// the owner can place it in Settings → Sources.
type Provider interface {
	Info() Info
}

// CodeLookup is implemented by sources that find editions by code.
type CodeLookup interface {
	// Lookup asks for one code (ISBN, ISSN, EAN, UPC). It returns the
	// edition(s) found, nil when there is none, or an error.
	Lookup(ctx context.Context, f Fetcher, c Code, key string) ([]Record, error)
}

// CatNoLookup is implemented by sources that find records and films by the
// publisher's catalogue number ("SX 1626", "DVD 80027"), as printed on the
// spine or label (ADD-140). The source tries its own spellings
// (CatNoVariants).
type CatNoLookup interface {
	LookupCatNo(ctx context.Context, f Fetcher, catno, key string) ([]Record, error)
}

// PrefixSurvey is implemented by sources that can list releases whose
// barcode starts with a GS1 company prefix (ADD-190): what one company's
// barcodes usually are (films or music) and its labels. Records need only
// MediaType and Publisher.
type PrefixSurvey interface {
	Survey(ctx context.Context, f Fetcher, prefix, key string) ([]Record, error)
}

// Searcher is implemented by sources that have a title/author search
// (ADD-130); the others are skipped in text searches.
type Searcher interface {
	Search(ctx context.Context, f Fetcher, q SearchQuery, key string) ([]Record, error)
}

// Enricher is implemented by sources that add to a candidate another source
// found: TMDB gives a film's director, cast and poster for the title a
// national catalogue found by barcode (LKP-030). It is asked only for
// candidates of the families in its Info.Media, and its fields fill gaps:
// the edition data of the catalogues win.
type Enricher interface {
	Enrich(ctx context.Context, f Fetcher, m Merged, key string) ([]Record, error)
}

// LateEnricher is an Enricher that needs what the other enrichers add, such
// as the TMDB id of a film (fanart.tv posters): it is asked in a second
// round, with the candidate the first round completed.
type LateEnricher interface {
	Enricher
	Late()
}

// Info describes a source to the rest of SynLibris.
type Info struct {
	Name  string   // stable id, stored in settings, records and caches
	Label string   // shown to people
	Hosts []string // API and cover hosts for the allow-list (LKP-110); "*.x" matches subdomains
	// SharedHosts are allowed for the source (redirects of its images) but
	// do not identify it: MusicBrainz's covers redirect to archive.org,
	// whose mirrors also serve Open Library's.
	SharedHosts []string
	NeedsKey    bool          // the owner enters a key in Settings → Sources
	TestCode    string        // a code the source holds, for Test connection (LKP-100)
	DailyLimit  int           // free requests per day; 0 = none published (LKP-070)
	Timeout     time.Duration // per-request limit; 0 = SourceTimeout
	OpenText    bool          // answers free text ranked by relevance (two-step cover search, ADD-130)
	// CoverRank: the source gives book covers; lower is preferred (LKP-130:
	// e-ISBN > Google Books > Open Library). 0 = its covers are not used.
	CoverRank int
	// ISBNPrefixes: the source only holds books with these ISBN-13 prefixes
	// (e-ISBN: Polish 97883); empty = any. Used to skip pointless requests.
	ISBNPrefixes []string
	Rank         int // default place in the list, lower first, before the owner sets an order
	// Media: the media families the source holds; empty means books only.
	// Code lookups of music or film barcodes, music and film searches,
	// enrichment and the covers of those families use it (CAT-020).
	Media []mediatype.Family
	// TestQuery: for a source without a code lookup (TMDB), Test connection
	// searches this instead of TestCode.
	TestQuery SearchQuery
	// TestIDs: for a source that only enriches (fanart.tv, TheAudioDB), Test
	// connection enriches a candidate titled TestQuery.Title with these
	// identifiers.
	TestIDs map[string]string
	// CacheTTL: how long answers are kept, if the source's terms allow less
	// than CacheTTL (Discogs: 6 hours). 0 = CacheTTL.
	CacheTTL time.Duration
	// Leads: fields in which this source wins over sources asked before it
	// (TMDB: the film's people, original title and synopsis; the edition
	// data stay the catalogue's). Supported: people, original_title,
	// description, genres, runtime.
	Leads []string
	// Attribution: the notice the source's terms require wherever its data
	// appears (LKP-140), e.g. "Data provided by Discogs."; "" = none.
	Attribution string
}

// Holds reports whether the source holds a media family.
func (in Info) Holds(f mediatype.Family) bool {
	if len(in.Media) == 0 {
		return f == mediatype.Book || f == ""
	}
	return slices.Contains(in.Media, f)
}

// SearchQuery is a text search at the sources (ADD-130). Media chooses the
// sources: books (""), music (artist in Author) or films.
type SearchQuery struct {
	Title  string           `json:"title"`
	Author string           `json:"author"`
	Text   string           `json:"q"`
	Year   int              `json:"year,omitempty"`
	Media  mediatype.Family `json:"media,omitempty"`
	// Country (ISO 3166, "PL") of the market the item was made for, from
	// its barcode (GS1 prefix, ADD-200): that country's records come first
	// and film titles are asked in its language
	Country string `json:"country,omitempty"`
}

// Merged is the combined candidate with per-field sources (LKP-040).
type Merged struct {
	Record
	FieldSources map[string]string `json:"field_sources"`
	Sources      []string          `json:"sources"`
}

// Merge picks each field from the highest-priority record that has it.
func Merge(recs []Record) Merged {
	m := Merged{FieldSources: map[string]string{}, Record: Record{Identifiers: map[string]string{}}}
	set := func(field string, has bool, src string, apply func()) {
		if has && m.FieldSources[field] == "" {
			apply()
			m.FieldSources[field] = src
		}
	}
	for _, r := range recs {
		m.Sources = append(m.Sources, r.Source)
		set("media_type", r.MediaType != "", r.Source, func() { m.MediaType = r.MediaType })
		set("title", r.Title != "", r.Source, func() { m.Title = r.Title })
		set("subtitle", r.Subtitle != "", r.Source, func() { m.Subtitle = r.Subtitle })
		set("original_title", r.OriginalTitle != "", r.Source, func() { m.OriginalTitle = r.OriginalTitle })
		set("people", len(r.People) > 0, r.Source, func() { m.People = r.People })
		set("publisher", r.Publisher != "", r.Source, func() { m.Publisher = r.Publisher })
		set("place", r.Place != "", r.Source, func() { m.Place = r.Place })
		set("published_year", r.Year > 0, r.Source, func() { m.Year = r.Year })
		set("language", r.Language != "", r.Source, func() { m.Language = r.Language })
		set("edition", r.Edition != "", r.Source, func() { m.Edition = r.Edition })
		set("pages", r.Pages > 0, r.Source, func() { m.Pages = r.Pages })
		set("description", r.Description != "", r.Source, func() { m.Description = r.Description })
		set("series", r.Series != "", r.Source, func() { m.Series, m.SeriesNumber = r.Series, r.SeriesNumber })
		set("subjects", len(r.Subjects) > 0, r.Source, func() { m.Subjects = r.Subjects })
		set("genres", len(r.Genres) > 0, r.Source, func() { m.Genres = r.Genres })
		// exact millimetres (ONIX) beat a height in centimetres (MARC 300 $c)
		set("dimensions", r.Dimensions != "", r.Source, func() { m.Dimensions = r.Dimensions })
		if strings.Contains(r.Dimensions, "×") && !strings.Contains(m.Dimensions, "×") {
			m.Dimensions, m.FieldSources["dimensions"] = r.Dimensions, r.Source
		}
		set("binding", r.Binding != "", r.Source, func() { m.Binding = r.Binding })
		set("illustrations", r.Illustrations != "", r.Source, func() { m.Illustrations = r.Illustrations })
		set("original_language", r.OriginalLanguage != "", r.Source, func() { m.OriginalLanguage = r.OriginalLanguage })
		set("price", r.Price != "", r.Source, func() { m.Price = r.Price })
		set("classification", len(r.Classification) > 0, r.Source, func() { m.Classification = r.Classification })
		set("audience", r.Audience != "", r.Source, func() { m.Audience = r.Audience })
		set("catalogue_notes", len(r.Notes) > 0, r.Source, func() { m.Notes = r.Notes })
		set("contents", len(r.Contents) > 0, r.Source, func() { m.Contents = r.Contents })
		set("format", r.Format != "", r.Source, func() { m.Format = r.Format })
		set("runtime", r.Runtime > 0, r.Source, func() { m.Runtime = r.Runtime })
		set("tracks", len(r.Tracks) > 0, r.Source, func() { m.Tracks = r.Tracks })
		set("country", r.Country != "", r.Source, func() { m.Country = r.Country })
		set("region", r.Region != "", r.Source, func() { m.Region = r.Region })
		set("audio_languages", len(r.AudioLanguages) > 0, r.Source, func() { m.AudioLanguages = r.AudioLanguages })
		set("subtitle_languages", len(r.SubtitleLanguages) > 0, r.Source, func() { m.SubtitleLanguages = r.SubtitleLanguages })
		set("age_rating", r.AgeRating != "", r.Source, func() { m.AgeRating = r.AgeRating })
		for k, v := range r.Links { // every source's record page, not only the winner's
			if m.Links == nil {
				m.Links = map[string]string{}
			}
			m.Links[k] = v
		}
		for k, v := range r.Identifiers {
			if _, ok := m.Identifiers[k]; !ok {
				m.Identifiers[k] = v
			}
		}
	}
	m.Source = ""
	return m
}

var (
	reTags   = regexp.MustCompile(`(?i)<br\s*/?>|</p>`)
	reAnyTag = regexp.MustCompile(`<[^>]*>`)
	reSpaces = regexp.MustCompile(`[ \t]+`)
	reYear   = regexp.MustCompile(`\b(1[4-9]\d\d|20\d\d)\b`)
	reDates  = regexp.MustCompile(`\s*\([^)]*\d{3,4}[^)]*\)`)
	rePages  = regexp.MustCompile(`(\d+)\s*(?:s\.|p\.|pages|S\.|stron)`)
)

// plainText turns provider HTML into plain text.
func plainText(s string) string {
	s = html.UnescapeString(s)
	s = reTags.ReplaceAllString(s, "\n")
	s = reAnyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// trimPunct removes ISBD punctuation at the end of MARC subfields.
func trimPunct(s string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), " /:;,.="))
}

func firstYear(s string) int {
	m := reYear.FindString(s)
	y, _ := strconv.Atoi(m)
	return y
}

func firstPages(s string) int {
	m := rePages.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// personName turns "Lem, Stanisław (1921-2006)." into "Stanisław Lem".
func personName(s string) string {
	s = reDates.ReplaceAllString(s, "")
	s = trimPunct(s)
	if i := strings.Index(s, ", "); i > 0 && !strings.Contains(s[i+2:], ",") {
		s = s[i+2:] + " " + s[:i]
	}
	return strings.TrimSpace(s)
}

// ISO 639-2 codes of the common languages → ISO 639-1.
var lang3 = map[string]string{"pol": "pl", "eng": "en", "ger": "de", "deu": "de", "fre": "fr", "fra": "fr", "rus": "ru", "ukr": "uk", "cze": "cs", "ces": "cs",
	"ita": "it", "spa": "es", "lat": "la", "slo": "sk", "slk": "sk", "hun": "hu", "dut": "nl", "nld": "nl", "swe": "sv", "nor": "no", "dan": "da", "fin": "fi",
	"lit": "lt", "bel": "be", "heb": "he", "yid": "yi", "jpn": "ja", "chi": "zh", "zho": "zh", "por": "pt"}

// polish language names used in BN flat fields.
var langPl = map[string]string{"polski": "pl", "angielski": "en", "niemiecki": "de", "francuski": "fr", "rosyjski": "ru", "ukraiński": "uk", "czeski": "cs", "włoski": "it", "hiszpański": "es"}

func normLang(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if v, ok := lang3[s]; ok {
		return v
	}
	if v, ok := langPl[s]; ok {
		return v
	}
	if len(s) == 2 {
		return s
	}
	return ""
}
