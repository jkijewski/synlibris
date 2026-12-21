package lookup

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// getOnly hides Post: a fetcher that cannot send a body.
type getOnly struct{ f *fakeFetcher }

func (g getOnly) Get(ctx context.Context, source, url string, h map[string]string) (int, []byte, error) {
	return g.f.Get(ctx, source, url, h)
}

// spec: LKP-130 — Hardcover finds an edition by ISBN with the owner's token
// and gives only the edition's own cover.
func TestHardcoverLookup(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"api.hardcover.app": "hardcover_9780261103573.json"}}
	c, _ := Normalize("9780261103573")
	recs, err := Hardcover{}.Lookup(context.Background(), f, c, "Bearer abc")
	if err != nil || len(recs) != 1 {
		t.Fatalf("lookup: %v %v", err, recs)
	}
	r := recs[0]
	if r.Title != "The Hobbit" || r.Pages != 310 || r.Year != 1991 || r.Publisher != "HarperCollins" || r.Identifiers["isbn13"] != "9780261103573" {
		t.Errorf("record: %+v", r)
	}
	if len(r.CoverURLs) != 1 || r.CoverURLs[0] != "https://assets.hardcover.app/edition/123456/cover.jpg" || r.Links["hardcover"] != "https://hardcover.app/books/the-hobbit" {
		t.Errorf("cover/link: %v %v", r.CoverURLs, r.Links)
	}
	if _, err := (Hardcover{}).Lookup(context.Background(), f, c, ""); err == nil {
		t.Error("no token must be an error")
	}
	if _, err := (Hardcover{}).Lookup(context.Background(), getOnly{f}, c, "abc"); err == nil {
		t.Error("a fetcher without POST must be an error")
	}
	for in, want := range map[string]string{"abc": "Bearer abc", "Bearer abc": "Bearer abc", " bearer  abc ": "Bearer abc"} {
		if got := hardcoverAuth(in); got != want {
			t.Errorf("hardcoverAuth(%q) = %q", in, got)
		}
	}
	if recs, err := parseHardcover([]byte(`{"errors":[{"message":"field 'x' not found"}]}`)); err == nil || recs != nil {
		t.Error("GraphQL errors must be reported")
	}
}

// spec: LKP-130 — fanart.tv gives a record's album cover by its MusicBrainz
// release group (looked up from the release), most liked first, https only.
func TestFanartAlbumCover(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{
		"musicbrainz.org/ws/2/release/8900bd3d":     "musicbrainz_release_8900bd3d_rg.json",
		"webservice.fanart.tv/v3/music/albums/0b2a": "fanarttv_album_synthetic.json",
	}}
	m := Merged{Record: Record{MediaType: "cd", Title: "Meddle", Identifiers: map[string]string{"musicbrainz_id": "8900bd3d-704d-4f04-8398-b2fbff8e4e0b"}}}
	recs, err := FanartTV{}.Enrich(context.Background(), f, m, "KEY")
	if err != nil || len(recs) != 1 {
		t.Fatalf("enrich: %v %v", err, recs)
	}
	want := []string{"https://assets.fanart.tv/fanart/music/x/albumcover/meddle-b.jpg", "https://assets.fanart.tv/fanart/music/x/albumcover/meddle-a.jpg"}
	if !slices.Equal(recs[0].CoverURLs, want) || recs[0].Source != "fanarttv" {
		t.Errorf("covers: %v", recs[0].CoverURLs)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "musicbrainz") && !strings.Contains(c, "release-groups") {
			t.Errorf("release looked up without its group: %s", c)
		}
	}
}

// spec: LKP-130 — fanart.tv film posters: the item's language first, then
// English, by TMDB id; without a TMDB id nothing is asked.
func TestFanartFilmPoster(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"webservice.fanart.tv/v3/movies/603": "fanarttv_movie_603.json"}}
	m := Merged{Record: Record{MediaType: "dvd", Title: "Matrix", Language: "pl", Identifiers: map[string]string{"tmdb_id": "603"}}}
	recs, err := FanartTV{}.Enrich(context.Background(), f, m, "KEY")
	if err != nil || len(recs) != 1 || len(recs[0].CoverURLs) != 2 || !strings.HasSuffix(recs[0].CoverURLs[0], "/pl.jpg") || !strings.HasSuffix(recs[0].CoverURLs[1], "/en.jpg") {
		t.Fatalf("posters: %v %v", err, recs)
	}
	f.calls = nil
	m.Identifiers = map[string]string{}
	if recs, err := (FanartTV{}).Enrich(context.Background(), f, m, "KEY"); err != nil || recs != nil || len(f.calls) != 0 {
		t.Errorf("without a TMDB id: %v %v %v", recs, err, f.calls)
	}
}

// spec: LKP-130 — TheAudioDB gives the album cover by release group.
func TestTheAudioDBCover(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"theaudiodb.com/api/v1/json/123/album-mb.php?i=1b022e01": "theaudiodb_album_1b022e01.json"}}
	m := Merged{Record: Record{MediaType: "cd", Identifiers: map[string]string{"musicbrainz_rg": "1b022e01-4da6-387b-8658-8678046e4cef"}}}
	recs, err := TheAudioDB{}.Enrich(context.Background(), f, m, "123")
	if err != nil || len(recs) != 1 || len(recs[0].CoverURLs) == 0 || !strings.HasPrefix(recs[0].CoverURLs[0], "https://r2.theaudiodb.com/images/media/album/thumb/") {
		t.Fatalf("cover: %v %v", err, recs)
	}
	if recs[0].Title != "Nevermind" || !strings.HasPrefix(recs[0].Links["theaudiodb"], "https://www.theaudiodb.com/album/") {
		t.Errorf("record: %+v", recs[0])
	}
	if _, err := (TheAudioDB{}).Enrich(context.Background(), f, m, "a/b"); err == nil {
		t.Error("a key with a slash must be refused")
	}
}

// spec: LKP-160 — EnrichFrom asks one source about an item's stored data:
// not for a family it does not hold, skipped without a key, and with a key
// its covers come back in cover order.
func TestEnrichFrom(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"theaudiodb.com/api/v1/json/123/album-mb.php?i=1b022e01": "theaudiodb_album_1b022e01.json"}}
	s := newService(t, f)
	ctx := context.Background()
	book := Merged{Record: Record{MediaType: "book", Title: "x"}}
	if res, err := s.EnrichFrom(ctx, "theaudiodb", book); err != nil || res.Attempts[0].Result != "not_supported" {
		t.Errorf("book: %v %+v", err, res)
	}
	cd := Merged{Record: Record{MediaType: "cd", Identifiers: map[string]string{"musicbrainz_rg": "1b022e01-4da6-387b-8658-8678046e4cef"}}}
	if res, err := s.EnrichFrom(ctx, "theaudiodb", cd); err != nil || res.Attempts[0].Result != "skipped_no_key" {
		t.Errorf("no key: %v %+v", err, res)
	}
	if err := s.SetCredential(ctx, "theaudiodb", "123"); err != nil {
		t.Fatal(err)
	}
	res, err := s.EnrichFrom(ctx, "theaudiodb", cd)
	if err != nil || len(res.CoverURLs) == 0 || !strings.Contains(res.CoverURLs[0], "theaudiodb.com") {
		t.Fatalf("with key: %v %+v", err, res)
	}
	if _, err := s.EnrichFrom(ctx, "nosuch", cd); err == nil {
		t.Error("unknown source")
	}
}

// spec: LKP-130 — cover order per family: Hardcover after Open Library for
// books; TheAudioDB then fanart.tv after the Cover Art Archive for records;
// fanart.tv after TMDB for films.
func TestNewCoverSourcesOrder(t *testing.T) {
	ps := All()
	books := CoverSources(ps, "book", "9780261103573")
	if i, j := slices.Index(books, "openlibrary"), slices.Index(books, "hardcover"); i < 0 || j < i {
		t.Errorf("books: %v", books)
	}
	music := CoverSources(ps, "music", "")
	if !slices.Equal(music, []string{"discogs", "musicbrainz", "theaudiodb", "fanarttv"}) {
		t.Errorf("music: %v", music)
	}
	if film := CoverSources(ps, "film", ""); !slices.Equal(film, []string{"tmdb", "fanarttv"}) {
		t.Errorf("film: %v", film)
	}
}
