package lookup

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

func readTest(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// spec: CAT-020 — a CD from Discogs has its tracklist and catalogue number
func TestParseDiscogsRelease(t *testing.T) {
	r, err := parseDiscogsRelease(readTest(t, "discogs_release_3421365.json"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Title != "Meddle" || r.MediaType != "cd" || r.Year != 2011 || r.Publisher != "EMI" || r.Country != "Europe" {
		t.Errorf("release: %+v", r)
	}
	if r.Identifiers["catalogue_no"] != "50999 028942 2 5" || r.Identifiers["ean"] != "5099902894225" || r.Identifiers["discogs_id"] != "3421365" {
		t.Errorf("identifiers: %v", r.Identifiers)
	}
	if len(r.People) != 1 || r.People[0].Name != "Pink Floyd" || r.People[0].Role != "artist" {
		t.Errorf("people: %v", r.People)
	}
	if len(r.Tracks) != 6 || r.Tracks[0] != (Track{Disc: 1, Position: "1", Title: "One Of These Days", Length: "5:55"}) {
		t.Errorf("tracks: %+v", r.Tracks)
	}
	if !strings.HasPrefix(r.Format, "CD, Album") || len(r.CoverURLs) == 0 || !strings.HasPrefix(r.CoverURLs[0], "https://i.discogs.com/") {
		t.Errorf("format %q covers %v", r.Format, r.CoverURLs)
	}
	if !slices.Contains(r.Genres, "Rock") || r.Links["discogs"] == "" {
		t.Errorf("genres %v links %v", r.Genres, r.Links)
	}
}

func TestDiscogsTracksDiscs(t *testing.T) {
	got := discogsTracks([]discogsTrack{
		{Type: "heading", Title: "Disc One"},
		{Position: "1-1", Type: "track", Title: "A"},
		{Position: "CD2-3", Type: "track", Title: "B", Duration: "3:10"},
		{Position: "A1", Type: "track", Title: "C"},
		{Type: "index", Title: "Suite", SubTracks: []discogsTrack{{Position: "B1a", Type: "track", Title: "D"}}},
	})
	want := []Track{{Disc: 1, Position: "1", Title: "A"}, {Disc: 2, Position: "3", Title: "B", Length: "3:10"}, {Disc: 1, Position: "A1", Title: "C"}, {Disc: 1, Position: "B1a", Title: "D"}}
	if !slices.Equal(got, want) {
		t.Errorf("tracks = %+v", got)
	}
}

// spec: LKP-030 — music by barcode: Discogs first (with a token), then
// MusicBrainz; tracklist, catalogue number and covers in priority order.
func TestMusicLookupByBarcode(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{
		"api.discogs.com/database/search": "discogs_search_5099902894225.json",
		"api.discogs.com/releases/":       "discogs_release_3421365.json",
		"musicbrainz.org/ws/2/release?":   "musicbrainz_5099902894225.json",
		"musicbrainz.org/ws/2/release/":   "musicbrainz_release_8900bd3d.json",
		"services.dnb.de":                 "dnb_5099902894225.xml",
	}}
	s := newService(t, f)
	ctx := context.Background()
	if err := s.SetCredential(ctx, "discogs", "token123456"); err != nil {
		t.Fatal(err)
	}
	res, err := s.Lookup(ctx, "5099902894225")
	if err != nil || res.Candidate == nil {
		t.Fatalf("lookup: %v %+v", err, res)
	}
	m := res.Candidate
	if m.MediaType != "cd" || m.Title != "Meddle" || m.FieldSources["title"] != "discogs" || len(m.Tracks) != 6 {
		t.Errorf("candidate: %s %q from %s, %d tracks", m.MediaType, m.Title, m.FieldSources["title"], len(m.Tracks))
	}
	if m.Identifiers["ean"] != "5099902894225" || m.Identifiers["catalogue_no"] == "" || m.Identifiers["musicbrainz_id"] == "" {
		t.Errorf("identifiers: %v", m.Identifiers)
	}
	if len(res.CoverURLs) < 2 || !strings.Contains(res.CoverURLs[0], "discogs") || !slices.ContainsFunc(res.CoverURLs, func(u string) bool { return strings.Contains(u, "coverartarchive.org") }) {
		t.Errorf("covers: %v", res.CoverURLs)
	}
	if tr, ok := m.Details["tracks"].([]Track); !ok || len(tr) != 6 {
		t.Errorf("details: %v", m.Details)
	}
	// the catalogue number goes to BN to complete a Polish release (BN has none here)
	if !slices.ContainsFunc(res.Attempts, func(a Attempt) bool { return a.Source == "bn" && strings.Contains(a.Label, "more details") }) {
		t.Errorf("BN not asked by catalogue number: %+v", res.Attempts)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "token123456") {
			t.Error("the token must travel in a header, not the URL")
		}
	}
}

// spec: LKP-030 — without a token Discogs is skipped without an error and
// MusicBrainz still finds the record
func TestMusicLookupWithoutDiscogsToken(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{
		"musicbrainz.org/ws/2/release?": "musicbrainz_5099902894225.json",
		"musicbrainz.org/ws/2/release/": "musicbrainz_release_8900bd3d.json",
	}}
	res, _ := newService(t, f).Lookup(context.Background(), "5099902894225")
	if res.Candidate == nil || res.Candidate.FieldSources["title"] != "musicbrainz" || len(res.Candidate.Tracks) != 6 {
		t.Fatalf("candidate: %+v", res.Candidate)
	}
	if res.Candidate.Tracks[0].Length != "5:56" || res.Candidate.MediaType != "cd" {
		t.Errorf("track: %+v", res.Candidate.Tracks[0])
	}
	for _, a := range res.Attempts {
		if a.Source == "discogs" && a.Result != "skipped_no_key" {
			t.Errorf("discogs: %+v", a)
		}
	}
}

// spec: CAT-020 — MARC records say what they are: DNB's CD by EAN
func TestDNBMusicRecord(t *testing.T) {
	ms, err := parseMARCXML(readTest(t, "dnb_5099902894225.xml"))
	if err != nil || len(ms) != 1 {
		t.Fatal(err)
	}
	r := ms[0].toRecord("dnb")
	if r.MediaType != "cd" || r.Identifiers["catalogue_no"] != "50999 028942 2 5" || r.Title != "Meddle" {
		t.Errorf("dnb: %s %v %q", r.MediaType, r.Identifiers, r.Title)
	}
	if slices.Contains(r.Genres, "CD") {
		t.Errorf("the carrier is not a genre: %v", r.Genres)
	}
}

// spec: ADD-140, CAT-020 — BN finds a DVD by its catalogue number; the
// record says DVD, runtime, sound track and language note
func TestBNFilmByCatalogueNumber(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"isbnIssn=DVD+80027": "bn_dvd_80027.json"}}
	s := newService(t, f)
	res, err := s.LookupCatNo(context.Background(), "DVD 80027", mediatype.Film)
	if err != nil || res.Candidate == nil {
		t.Fatalf("catno: %v %+v", err, res)
	}
	m := res.Candidate
	if m.MediaType != "dvd" || m.Runtime != 62 || m.Identifiers["catalogue_no"] != "DVD 80027" {
		t.Errorf("dvd: %s %d min %v", m.MediaType, m.Runtime, m.Identifiers)
	}
	if !slices.Contains(m.AudioLanguages, "en") || !slices.Contains(m.AudioLanguages, "pl") || !slices.ContainsFunc(m.Notes, func(n string) bool { return strings.Contains(n, "lektor") }) {
		t.Errorf("languages %v notes %v", m.AudioLanguages, m.Notes)
	}
	if !strings.Contains(m.Format, "DVD") || m.Pages != 0 {
		t.Errorf("format %q pages %d", m.Format, m.Pages)
	}
}

func TestCatNoVariants(t *testing.T) {
	for in, want := range map[string][]string{
		"SX1626":    {"SX1626", "SX 1626"},
		"LPP 003":   {"LPP 003", "LPP-003", "LPP003"},
		"33SX 1626": {"33SX 1626", "33SX-1626", "33SX1626", "SX 1626"},
	} {
		if got := CatNoVariants(in); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", in, got, want)
		}
	}
}

// spec: LKP-030 — film by barcode: the catalogue finds the edition, TMDB
// (with a key) adds director, cast and poster; the edition data stay.
func TestFilmEnrichedByTMDB(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{
		"catalogue.bnf.fr":               "bnf_film_synthetic.xml",
		"api.themoviedb.org/3/search":    "tmdb_search_matrix.json",
		"api.themoviedb.org/3/movie/603": "tmdb_movie_603.json",
	}}
	s := newService(t, f)
	ctx := context.Background()
	if err := s.SetCredential(ctx, "tmdb", "0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	res, err := s.Lookup(ctx, "3333297205719")
	if err != nil || res.Candidate == nil {
		t.Fatalf("lookup: %v %+v", err, res)
	}
	m := res.Candidate
	if m.MediaType != "dvd" || m.Title != "Matrix" || m.Year != 2003 || m.Publisher != "Warner Home Video" {
		t.Errorf("edition: %s %q %d %q", m.MediaType, m.Title, m.Year, m.Publisher)
	}
	if m.OriginalTitle != "The Matrix" || m.Identifiers["tmdb_id"] != "603" || m.AgeRating != "R" {
		t.Errorf("film: %q %v %q", m.OriginalTitle, m.Identifiers, m.AgeRating)
	}
	if len(m.People) == 0 || m.People[0].Role != "director" || m.FieldSources["people"] != "tmdb" {
		t.Errorf("people: %v from %s", m.People, m.FieldSources["people"])
	}
	if len(res.CoverURLs) == 0 || !strings.HasPrefix(res.CoverURLs[0], "https://image.tmdb.org/") {
		t.Errorf("poster: %v", res.CoverURLs)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "themoviedb") && !strings.Contains(c, "api_key=0123") {
			t.Errorf("v3 key not sent: %s", c)
		}
	}
	if k := cacheKey("https://api.themoviedb.org/3/movie/603?api_key=SECRET"); k != cacheKey("https://api.themoviedb.org/3/movie/603?api_key=OTHER") {
		t.Error("the TMDB key must not be part of the cache key")
	}
}

// spec: ADD-130 — a music search asks the music sources only, a film
// search TMDB; a TMDB read token travels as a bearer header.
func TestSearchByMedia(t *testing.T) {
	r := DefaultRouting()
	if ch := r.SearchChain("", mediatype.Music); ch[0] != "discogs" || slices.Contains(ch, "openlibrary") {
		t.Errorf("music chain %v", ch)
	}
	if ch := r.SearchChain("PL", mediatype.Film); ch[0] != "tmdb" || !slices.Contains(ch, "bn") {
		t.Errorf("film chain %v", ch)
	}
	f := &fakeFetcher{files: map[string]string{
		"api.themoviedb.org/3/search":    "tmdb_search_matrix.json",
		"api.themoviedb.org/3/movie/603": "tmdb_movie_603.json",
	}}
	s := newService(t, f)
	ctx := context.Background()
	_ = s.SetCredential(ctx, "tmdb", "eyJhbGciOi.eyJhdWQiOi.signature")
	s.HomeCountry = func(context.Context) string { return "PL" } // e-ISBN (books only) must not be asked
	recs, _, err := s.Search(ctx, SearchQuery{Title: "Matrix", Media: mediatype.Film})
	if err != nil || len(recs) == 0 || recs[0].Source != "tmdb" || recs[0].Runtime != 136 {
		t.Fatalf("film search: %v %+v", err, recs)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "openlibrary") || strings.Contains(c, "googleapis") || strings.Contains(c, "e-isbn") {
			t.Errorf("book source asked in a film search: %s", c)
		}
		if strings.Contains(c, "api_key") {
			t.Errorf("a read token goes in the header: %s", c)
		}
	}
	if _, _, err := s.Search(ctx, SearchQuery{Title: "x", Media: "games"}); err == nil {
		t.Error("unknown media accepted")
	}
}

// spec: LKP-100 — Test connection of a source without a code lookup uses
// its test search
func TestTestConnectionBySearch(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{
		"api.themoviedb.org/3/search":    "tmdb_search_matrix.json",
		"api.themoviedb.org/3/movie/603": "tmdb_movie_603.json",
	}}
	s := newService(t, f)
	ctx := context.Background()
	_ = s.SetCredential(ctx, "tmdb", "0123456789abcdef0123456789abcdef")
	if msg, err := s.Test(ctx, "tmdb"); err != nil || !strings.Contains(msg, "The Matrix") {
		t.Errorf("test: %q %v", msg, err)
	}
}

func TestMergeLeads(t *testing.T) {
	s := newService(t, &fakeFetcher{})
	res := &Result{}
	s.merge(res, []Record{
		{Source: "bn", MediaType: "dvd", Title: "Matrix", People: []Person{{Name: "Wachowski, Lana", Role: "director"}}, Description: "Opis wydania"},
		{Source: "tmdb", Title: "The Matrix", People: []Person{{Name: "Lana Wachowski", Role: "director"}, {Name: "Keanu Reeves", Role: "actor"}}, Description: "Set in the 22nd century"},
	})
	m := res.Candidate
	if m.Title != "Matrix" || len(m.People) != 2 || m.FieldSources["people"] != "tmdb" || m.FieldSources["title"] != "bn" || !strings.HasPrefix(m.Description, "Set in") {
		t.Errorf("merge: %+v", m)
	}
}
