package lookup

import (
	"context"
	"strings"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// stubBooks finds nothing; stubMusic finds an album only by the right
// words ("BLUES FOR BIG" finds "Blues For Big Town", "… TOTAN" nothing).
type stubBooks struct {
	Provider
	queries []SearchQuery
}

func (p *stubBooks) Info() Info { return Info{Name: "books", Label: "Books"} }
func (p *stubBooks) Search(_ context.Context, _ Fetcher, q SearchQuery, _ string) ([]Record, error) {
	p.queries = append(p.queries, q)
	return nil, nil
}

type stubMusic struct {
	Provider
	queries []SearchQuery
}

func (p *stubMusic) Info() Info {
	return Info{Name: "music", Label: "Music", Media: []mediatype.Family{mediatype.Music}}
}
func (p *stubMusic) Search(_ context.Context, _ Fetcher, q SearchQuery, _ string) ([]Record, error) {
	p.queries = append(p.queries, q)
	if strings.EqualFold(q.Title, "BLUES FOR BIG") && q.Author == "John Lee Hooker" {
		return []Record{
			{Source: "music", Title: "Hooker", Identifiers: map[string]string{"discogs_id": "1"}},
			{Source: "music", Title: "Blues For Big Town", Identifiers: map[string]string{"discogs_id": "2"}},
		}, nil
	}
	return nil, nil
}

// spec: ADD-080 — a CD cover photographed without a code (a real John Lee
// Hooker CD, 2026-12-10): the music sources are asked and one misread word
// is dropped; the album comes first
func TestSearchCoverOfACDWithAMisreadWord(t *testing.T) {
	s := newService(t, &fakeFetcher{})
	b, m := &stubBooks{}, &stubMusic{}
	s.Providers = []Provider{b, m}
	s.Routing = Routing{Search: []string{"books"}, SearchMedia: map[string][]string{"music": {"music"}}}
	recs, att, err := s.Search(context.Background(), SearchQuery{Title: "BLUES FOR BIG TOTAN", Author: "John Lee Hooker"})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) == 0 || recs[0].Title != "Blues For Big Town" {
		t.Fatalf("records %+v", recs)
	}
	if len(m.queries) < 2 || m.queries[0].Title != "BLUES FOR BIG TOTAN" || m.queries[1].Title != "BLUES FOR BIG" {
		t.Errorf("music queries %+v", m.queries)
	}
	found := false
	for _, a := range att {
		if a.Label == "Music (music) (title BLUES FOR BIG)" && a.Result == "found" {
			found = true
		}
	}
	if !found {
		t.Errorf("attempts %+v", att)
	}
	// once found, the title without its first word is not asked
	for _, q := range m.queries {
		if q.Title == "FOR BIG TOTAN" {
			t.Errorf("asked %q after a match", q.Title)
		}
	}
}

func TestNearTitle(t *testing.T) {
	for _, c := range []struct {
		rec, read string
		want      bool
	}{
		{"Blues For Big Town", "BLUES FOR BIG TOTAN", true},
		{"Percy Jackson: Morze Potworów", "Percy Jackson Morze Potworow", true},
		{"Lalka", "Lalka", true},
		{"Hooker", "BLUES FOR BIG TOTAN", false},
		{"Pan Tadeusz", "Lalka", false},
	} {
		if got := nearTitle(c.rec, c.read); got != c.want {
			t.Errorf("nearTitle(%q, %q) = %v", c.rec, c.read, got)
		}
	}
}
