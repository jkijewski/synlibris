package lookup

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// TMDB is The Movie Database (api.themoviedb.org): the film behind a DVD,
// Blu-ray, VHS or VCD edition: original title, director, cast, runtime,
// genres, poster (design 09, M3b). It has no barcode search, so it completes
// a candidate whose title a catalogue found by barcode (Enricher) and
// answers film title searches (a cover photo, typed title). It needs the
// owner's free key (themoviedb.org → Settings → API): the API key (v3) or
// the API Read Access Token both work. Non-commercial use, with the notice
// below wherever its data appears (LKP-140).
type TMDB struct{}

func (TMDB) Info() Info {
	return Info{Name: "tmdb", Label: "TMDB", Hosts: []string{"api.themoviedb.org", "image.tmdb.org"}, NeedsKey: true,
		TestQuery: SearchQuery{Title: "The Matrix", Year: 1999, Media: mediatype.Film}, Timeout: 8 * time.Second,
		Media: []mediatype.Family{mediatype.Film}, CoverRank: 1, Rank: 60, Leads: []string{"people", "original_title", "description", "genres"},
		Attribution: "This product uses the TMDB API but is not endorsed or certified by TMDB."}
}

func init() { Register(TMDB{}) }

// tmdbCast: actors kept, in billing order.
const tmdbCast = 8

type tmdbMovie struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	OriginalLang  string `json:"original_language"`
	Overview      string `json:"overview"`
	ReleaseDate   string `json:"release_date"`
	PosterPath    string `json:"poster_path"`
	Runtime       int    `json:"runtime"`
	IMDbID        string `json:"imdb_id"`
	Genres        []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Credits struct {
		Cast []struct {
			Name  string `json:"name"`
			Order int    `json:"order"`
		} `json:"cast"`
		Crew []struct {
			Name string `json:"name"`
			Job  string `json:"job"`
		} `json:"crew"`
	} `json:"credits"`
	ReleaseDates struct {
		Results []struct {
			Country string `json:"iso_3166_1"`
			Dates   []struct {
				Certification string `json:"certification"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
}

// get calls the API with the key as a parameter (v3 key) or a bearer token
// (read access token, a JWT with dots); the cache key never holds it.
func (p TMDB) get(ctx context.Context, f Fetcher, path string, v url.Values, key string) ([]byte, error) {
	if key == "" {
		return nil, platform.Invalid("no_key", "No TMDB key.")
	}
	h := map[string]string{"Accept": "application/json"}
	if strings.Count(key, ".") == 2 {
		h["Authorization"] = "Bearer " + key
	} else {
		v.Set("api_key", key)
	}
	if v.Get("language") == "" {
		v.Set("language", "en-US")
	}
	st, b, err := f.Get(ctx, "tmdb", "https://api.themoviedb.org/3"+path+"?"+v.Encode(), h)
	if err != nil {
		return nil, err
	}
	switch st {
	case 200:
		return b, nil
	case 404:
		return nil, nil
	}
	return nil, errHTTP("TMDB", st)
}

func (p TMDB) search(ctx context.Context, f Fetcher, title string, year int, key string, lang string) ([]tmdbMovie, error) {
	v := url.Values{"query": {title}, "include_adult": {"false"}, "page": {"1"}}
	if lang != "" {
		v.Set("language", lang)
	}
	if year > 0 {
		v.Set("year", strconv.Itoa(year))
	}
	b, err := p.get(ctx, f, "/search/movie", v, key)
	if err != nil || b == nil {
		return nil, err
	}
	var resp struct {
		Results []tmdbMovie `json:"results"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	return resp.Results, nil
}

func (p TMDB) details(ctx context.Context, f Fetcher, id int64, key string, lang string) (*tmdbMovie, error) {
	v := url.Values{"append_to_response": {"credits,release_dates"}}
	if lang != "" {
		v.Set("language", lang)
	}
	b, err := p.get(ctx, f, "/movie/"+strconv.FormatInt(id, 10), v, key)
	if err != nil || b == nil {
		return nil, err
	}
	var m tmdbMovie
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Search by film title (and year); the best match with full details.
func (p TMDB) Search(ctx context.Context, f Fetcher, q SearchQuery, key string) ([]Record, error) {
	title := q.Title
	if title == "" {
		title = q.Text
	}
	if title == "" {
		return nil, nil
	}
	// a film made for another market (ADD-200): titles in that country's
	// language ("Morze potworów"); TMDB finds the film by either title
	lang := ""
	if c, ok := gs1ByCode(q.Country); ok && c.Lang != "en" {
		lang = c.Lang + "-" + c.Code
	}
	ms, err := p.search(ctx, f, title, q.Year, key, lang)
	if err != nil || len(ms) == 0 {
		return nil, err
	}
	if len(ms) > 8 {
		ms = ms[:8]
	}
	out := make([]Record, 0, len(ms))
	d, err := p.details(ctx, f, ms[0].ID, key, lang)
	if err != nil {
		return nil, err
	}
	if d == nil {
		d = &ms[0]
	}
	out = append(out, tmdbRecord(*d))
	for _, m := range ms[1:] {
		out = append(out, tmdbRecord(m))
	}
	if lang != "" { // titles as released in that country
		for i := range out {
			out[i].Country = q.Country
		}
	}
	return out, nil
}

// Enrich finds the film of an edition by its title (the original title
// first when the catalogue gives one); only a film whose title matches is
// taken, and not one released after the edition.
func (p TMDB) Enrich(ctx context.Context, f Fetcher, m Merged, key string) ([]Record, error) {
	if m.Family() != mediatype.Film {
		return nil, nil
	}
	for _, title := range []string{m.OriginalTitle, filmTitle(m.Title)} {
		if title == "" {
			continue
		}
		ms, err := p.search(ctx, f, title, 0, key, "")
		if err != nil {
			return nil, err
		}
		for _, x := range ms {
			if y := firstYear(x.ReleaseDate); m.Year > 0 && y > m.Year {
				continue
			}
			if !sameTitle(x.Title, title) && !sameTitle(x.OriginalTitle, title) {
				continue
			}
			d, err := p.details(ctx, f, x.ID, key, "")
			if err != nil || d == nil {
				return nil, err
			}
			r := tmdbRecord(*d)
			r.Year = 0                        // the edition's year comes from the catalogue
			r.OriginalTitle = d.OriginalTitle // the edition's title is often translated
			return []Record{r}, nil
		}
	}
	return nil, nil
}

// filmTitle drops what editions add to a title: "Matrix [DVD]", "Amelia
// (wydanie specjalne)", "Title : subtitle".
func filmTitle(t string) string {
	for _, sep := range []string{" [", " (", " : ", " / "} {
		if i := strings.Index(t, sep); i > 0 {
			t = t[:i]
		}
	}
	return strings.TrimSpace(t)
}

// sameTitle compares titles folded and without a leading article ("The
// Matrix" = "Matrix", the title of a Polish edition).
func sameTitle(a, b string) bool {
	x, y := dropArticle(normTitle(platform.Fold(a))), dropArticle(normTitle(platform.Fold(b)))
	return x != "" && x == y
}

func dropArticle(t string) string {
	for _, a := range []string{"the ", "a ", "an ", "der ", "die ", "das ", "le ", "la ", "les ", "l ", "el ", "il "} {
		if r, ok := strings.CutPrefix(t, a); ok && r != "" {
			return r
		}
	}
	return t
}

func tmdbRecord(m tmdbMovie) Record {
	id := strconv.FormatInt(m.ID, 10)
	r := Record{Source: "tmdb", SourceID: id, Title: m.Title, Year: firstYear(m.ReleaseDate), Description: strings.TrimSpace(m.Overview),
		Runtime: m.Runtime, Identifiers: map[string]string{"tmdb_id": id},
		Links: map[string]string{"tmdb": "https://www.themoviedb.org/movie/" + id}}
	if m.OriginalTitle != "" && m.OriginalTitle != m.Title {
		r.OriginalTitle = m.OriginalTitle
	}
	r.OriginalLanguage = m.OriginalLang
	if m.IMDbID != "" {
		r.Identifiers["imdb_id"] = m.IMDbID
	}
	for _, c := range m.Credits.Crew {
		if c.Job == "Director" {
			r.People = append(r.People, Person{Name: c.Name, Role: "director"})
		}
	}
	for i, c := range m.Credits.Cast {
		if i == tmdbCast {
			break
		}
		r.People = append(r.People, Person{Name: c.Name, Role: "actor"})
	}
	for _, g := range m.Genres {
		r.Genres = append(r.Genres, g.Name)
	}
	// the age rating of the film's US release, else the first one given
	for _, pass := range []bool{true, false} {
		for _, rd := range m.ReleaseDates.Results {
			if pass && rd.Country != "US" {
				continue
			}
			for _, d := range rd.Dates {
				if d.Certification != "" && r.AgeRating == "" {
					r.AgeRating = d.Certification
					if rd.Country != "US" {
						r.AgeRating += " (" + rd.Country + ")"
					}
				}
			}
		}
	}
	if m.PosterPath != "" {
		r.CoverURLs = []string{"https://image.tmdb.org/t/p/w500" + m.PosterPath}
	}
	return r
}
