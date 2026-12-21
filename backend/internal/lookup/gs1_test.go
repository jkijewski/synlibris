package lookup

import (
	"context"
	"testing"
)

// spec: ADD-200 — the country of a barcode's GS1 prefix
func TestGS1CountryOf(t *testing.T) {
	for _, c := range []struct{ ean, code, lang string }{
		{"5903570154058", "PL", "pl"},
		{"4006381333931", "DE", "de"},
		{"3760002950304", "FR", "fr"},
		{"5099902894225", "GB", "en"},
		{"0082333176720", "US", "en"},
	} {
		g, ok := GS1CountryOf(c.ean)
		if !ok || g.Code != c.code || g.Lang != c.lang {
			t.Errorf("%s: %+v %v", c.ean, g, ok)
		}
	}
	for _, ean := range []string{"9788308000120", "9771234567003", "2001234567893", "123"} {
		if g, ok := GS1CountryOf(ean); ok {
			t.Errorf("%s: %+v", ean, g)
		}
	}
	if marcCountry("pl ") != "PL" || marcCountry("nyu") != "US" || marcCountry("xx ") != "" {
		t.Error("marcCountry")
	}
}

// stubFilms answers like TMDB and BN for "Percy Jackson Morze Potworów":
// an English record and a Polish catalogue record.
type stubFilm struct {
	Provider
	name, title, lang string
	queries           []SearchQuery
}

func (p *stubFilm) Info() Info { return Info{Name: p.name, Label: p.name} }
func (p *stubFilm) Search(_ context.Context, _ Fetcher, q SearchQuery, _ string) ([]Record, error) {
	p.queries = append(p.queries, q)
	return []Record{{Source: p.name, Title: p.title, Language: p.lang, Identifiers: map[string]string{p.name + "_id": "1"}}}, nil
}

// spec: ADD-200 — with a Polish barcode, Polish records come first and
// the Polish catalogue is asked even when the owner chose another region
func TestSearchCountryFirst(t *testing.T) {
	s := newService(t, &fakeFetcher{})
	en := &stubFilm{name: "en", title: "Percy Jackson: Sea of Monsters", lang: "en"}
	pl := &stubFilm{name: "pl", title: "Percy Jackson: morze potworów", lang: "pl"}
	s.Providers = []Provider{en, pl}
	s.Routing = Routing{Search: []string{"en"}, Countries: []Country{{Code: "PL", Name: "Poland", Sources: []string{"pl"}}}}
	recs, _, err := s.Search(context.Background(), SearchQuery{Title: "Percy Jackson", Country: "PL"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pl.queries) == 0 || len(recs) < 2 || recs[0].Source != "pl" {
		t.Fatalf("records %+v, pl asked %d times", recs, len(pl.queries))
	}
	// without a country the order is the chain's
	recs, _, _ = s.Search(context.Background(), SearchQuery{Title: "Percy Jackson"})
	if len(recs) == 0 || recs[0].Source != "en" {
		t.Errorf("no country: %+v", recs)
	}
}
