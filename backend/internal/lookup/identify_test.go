package lookup

import (
	"context"
	"strings"
	"sync"
	"testing"
)

// namedStub answers searches with fn; Name decides its place in the chains.
type namedStub struct {
	Provider
	name string
	mu   sync.Mutex
	qs   []SearchQuery
	fn   func(SearchQuery) []Record
}

func (p *namedStub) Info() Info {
	return Info{Name: p.name, Label: p.name, OpenText: p.name == "googlebooks" || p.name == "openlibrary"}
}

func (p *namedStub) Search(_ context.Context, _ Fetcher, q SearchQuery, _ string) ([]Record, error) {
	p.mu.Lock()
	p.qs = append(p.qs, q)
	p.mu.Unlock()
	return p.fn(q), nil
}

// spec: ADD-130 — two-step search for text read from a cover
func TestSearchIdentifiesBookByOpenTextThenAsksCatalogues(t *testing.T) {
	bn := &namedStub{name: "bn", fn: func(q SearchQuery) []Record {
		if q.Title == "Nowicjusz na pokładzie" && q.Author == "Blyth" {
			return []Record{{Source: "bn", Title: "Nowicjusz na pokładzie", Year: 1974, Publisher: "Wydawnictwo Morskie"}}
		}
		return nil
	}}
	gb := &namedStub{name: "googlebooks", fn: func(q SearchQuery) []Record {
		if q.Text != "" && strings.Contains(q.Text, "Nowicjusz") {
			return []Record{
				{Source: "googlebooks", Title: "Literatura piękna", Year: 1976},
				{Source: "googlebooks", Title: "Nowicjusz na pokładzie", Year: 1974, People: []Person{{Name: "Chay Blyth"}}},
			}
		}
		return nil
	}}
	s := newService(t, &fakeFetcher{})
	s.Providers = []Provider{bn, gb}
	s.Routing = Routing{Search: []string{"bn", "googlebooks"}}
	recs, att, err := s.Search(context.Background(), SearchQuery{Title: "Chay i Maureen Blyth Nowicjusz na pokładzie"})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) == 0 || recs[0].Source != "bn" || recs[0].Year != 1974 {
		t.Fatalf("records %+v", recs)
	}
	for _, r := range recs {
		if r.Title == "Literatura piękna" {
			t.Errorf("a record whose title was not on the cover was kept: %+v", r)
		}
	}
	var labels []string
	for _, a := range att {
		labels = append(labels, a.Label)
	}
	if j := strings.Join(labels, ","); !strings.Contains(j, "googlebooks (all words)") || !strings.Contains(j, "bn (found title)") {
		t.Errorf("attempts %s", j)
	}
}

func TestSurname(t *testing.T) {
	for in, want := range map[string]string{"Blyth, Chay (1940- )": "Blyth", "Chay Blyth": "Blyth", "Lem, Stanisław 1921-2006": "Lem", "": ""} {
		r := Record{}
		if in != "" {
			r.People = []Person{{Name: in}}
		}
		if got := surname(r); got != want {
			t.Errorf("surname(%q) = %q, want %q", in, got, want)
		}
	}
}

// spec: ADD-130 — a cover where only the author's name could be read, and
// without its Polish letter ("Sobieszczanski")
func TestSearchNameOnlyCoverWithMissingAccent(t *testing.T) {
	bn := &namedStub{name: "bn", fn: func(q SearchQuery) []Record {
		if q.Author == "Tomasz Sobieszczański" {
			return []Record{{Source: "bn", Title: "Tankowcem na ryby", Year: 2003, People: []Person{{Name: "Sobieszczański, Tomasz"}}}}
		}
		return nil // BN matches letters exactly
	}}
	gb := &namedStub{name: "googlebooks", fn: func(q SearchQuery) []Record {
		if q.Author == "Tomasz Sobieszczanski" || strings.Contains(q.Text, "Sobieszczanski") {
			return []Record{{Source: "googlebooks", Title: "Tankowcem na ryby", Year: 2003, People: []Person{{Name: "Tomasz Sobieszczański"}}}}
		}
		return nil
	}}
	s := newService(t, &fakeFetcher{})
	s.Providers = []Provider{bn, gb}
	s.Routing = Routing{Search: []string{"bn", "googlebooks"}}
	recs, att, err := s.Search(context.Background(), SearchQuery{Title: "Tomasz Sobieszczanski"})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) == 0 || recs[0].Source != "bn" {
		t.Fatalf("records %+v", recs)
	}
	var labels []string
	for _, a := range att {
		labels = append(labels, a.Label)
	}
	j := strings.Join(labels, ",")
	if !strings.Contains(j, "bn (as author)") || !strings.Contains(j, "bn (spelled Tomasz Sobieszczański)") {
		t.Errorf("attempts %s", j)
	}
}

func TestDisplayNameAndRespell(t *testing.T) {
	if d := displayName("Sobieszczański, Tomasz (1960- )"); d != "Tomasz Sobieszczański" {
		t.Errorf("displayName %q", d)
	}
	recs := []Record{{People: []Person{{Name: "Sobieszczański, Tomasz"}}}}
	if r := respell(recs, "Tomasz Sobieszczanski"); r != "Tomasz Sobieszczański" {
		t.Errorf("respell %q", r)
	}
	if r := respell(recs, "Tomasz Sobieszczański"); r != "" {
		t.Errorf("same spelling respelled to %q", r)
	}
}
