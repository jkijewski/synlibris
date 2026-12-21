package lookup

import (
	"context"
	"testing"
)

// stubSearch finds records only when the query has no author.
type stubSearch struct {
	Provider
	queries []SearchQuery
}

func (p *stubSearch) Info() Info { return Info{Name: "stub", Label: "Stub"} }

func (p *stubSearch) Search(_ context.Context, _ Fetcher, q SearchQuery, _ string) ([]Record, error) {
	p.queries = append(p.queries, q)
	if q.Author != "" {
		return nil, nil
	}
	return []Record{{Source: "stub", Title: q.Title, Identifiers: map[string]string{"isbn13": "9788381962469"}}}, nil
}

// spec: ADD-130 — a wrong author read from a cover must not hide a title match
func TestSearchRetriesWithTitleOnly(t *testing.T) {
	s := newService(t, &fakeFetcher{})
	p := &stubSearch{}
	s.Providers = []Provider{p}
	s.Routing = Routing{Search: []string{"stub"}}
	recs, att, err := s.Search(context.Background(), SearchQuery{Title: "Lalka", Author: "WYDAWNICTWO ZNAK"})
	if err != nil {
		t.Fatal(err)
	}
	// title+author finds nothing, the title alone 1 record, so the author alone is asked too
	if len(p.queries) != 3 || p.queries[1].Author != "" || p.queries[1].Title != "Lalka" || p.queries[2].Title != "" || p.queries[2].Author != "WYDAWNICTWO ZNAK" {
		t.Fatalf("queries %+v", p.queries)
	}
	if len(recs) != 1 || recs[0].Title != "Lalka" {
		t.Errorf("records %+v", recs)
	}
	if len(att) != 3 || att[1].Label != "Stub (title only)" || att[1].Result != "found" || att[2].Label != "Stub (author only)" {
		t.Errorf("attempts %+v", att)
	}
	// a title alone is searched once
	p.queries = nil
	if _, _, err := s.Search(context.Background(), SearchQuery{Title: "Lalka"}); err != nil || len(p.queries) != 1 {
		t.Errorf("title only: %v %d", err, len(p.queries))
	}
}
