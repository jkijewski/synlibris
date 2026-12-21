package lookup

import (
	"context"
	"slices"
	"testing"
)

// spec: LKP-170 — the owner's order of sources
func TestOwnerOrder(t *testing.T) {
	ctx := context.Background()
	s := newService(t, &fakeFetcher{})
	chain := []string{"bn", "eisbn", "openlibrary", "googlebooks", "dnb", "bnf"}
	if got := s.Ordered(ctx, chain); !slices.Equal(got, chain) || s.CustomOrder(ctx) {
		t.Fatalf("no order set: %v", got)
	}
	var names []string
	for _, p := range All() {
		names = append(names, p.Info().Name)
	}
	// Open Library to the top, BN to the bottom
	order := append([]string{"openlibrary"}, slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == "openlibrary" || n == "bn" })...)
	order = append(order, "bn")
	if err := s.SetOrder(ctx, order); err != nil {
		t.Fatal(err)
	}
	want := []string{"openlibrary", "eisbn", "dnb", "bnf", "googlebooks", "bn"}
	if got := s.Ordered(ctx, chain); !slices.Equal(got, want) {
		t.Fatalf("ordered %v, want %v", got, want)
	}
	src := s.Sources(ctx, true)
	if src[0].Name != "openlibrary" || src[len(src)-1].Name != "bn" || !s.CustomOrder(ctx) {
		t.Fatalf("sources list %s … %s", src[0].Name, src[len(src)-1].Name)
	}
	// incomplete or repeated lists are refused, the order stays
	if err := s.SetOrder(ctx, []string{"bn"}); err == nil {
		t.Fatal("incomplete order accepted")
	}
	dup := slices.Clone(order)
	dup[1] = dup[0]
	if err := s.SetOrder(ctx, dup); err == nil {
		t.Fatal("repeated source accepted")
	}
	if !s.CustomOrder(ctx) {
		t.Fatal("order lost")
	}
	// back to automatic
	if err := s.SetOrder(ctx, nil); err != nil || s.CustomOrder(ctx) {
		t.Fatalf("reset: %v", err)
	}
	if got := s.Ordered(ctx, chain); !slices.Equal(got, chain) {
		t.Fatalf("after reset %v", got)
	}
}

// Sources are modules: each registers itself with a complete description,
// and the routing table names only registered sources.
func TestRegistry(t *testing.T) {
	all := All()
	seen := map[string]bool{}
	for i, p := range all {
		in := p.Info()
		if in.Name == "" || in.Label == "" || len(in.Hosts) == 0 || (in.TestCode == "" && in.TestQuery.Title == "") {
			t.Errorf("%q: incomplete Info %+v", in.Name, in)
		}
		if seen[in.Name] {
			t.Errorf("%q twice", in.Name)
		}
		seen[in.Name] = true
		if i > 0 && all[i-1].Info().Rank > in.Rank {
			t.Errorf("not in rank order at %q", in.Name)
		}
	}
	r := DefaultRouting()
	check := func(where string, names []string) {
		for _, n := range names {
			if !seen[n] {
				t.Errorf("routing %s names unknown source %q", where, n)
			}
		}
	}
	for _, g := range r.Groups {
		check(g.Prefix, g.Chain)
	}
	for _, g := range r.EANGroups {
		check("ean "+g.Prefix, g.Chain)
	}
	for _, c := range r.Countries {
		check(c.Code, c.Sources)
	}
	check("search", r.Search)
	check("catalogue number", r.CatNo)
	check("music_or_film", r.MusicOrFilm)
	for m, ch := range r.SearchMedia {
		check("search "+m, ch)
	}
	for _, n := range r.Search {
		for _, p := range all {
			if p.Info().Name == n {
				if _, ok := p.(Searcher); !ok {
					t.Errorf("search chain names %q, which has no Search", n)
				}
			}
		}
	}
	for url, want := range map[string]string{
		"https://covers.openlibrary.org/b/isbn/9780261103573-L.jpg?default=false": "openlibrary",
		"https://ia800100.us.archive.org/x.jpg":                                   "openlibrary",
		"http://books.google.com/books/content?id=x&img=1":                        "googlebooks",
		"https://e-isbn.pl/IsbnWeb/resources/x.pdf":                               "eisbn",
		"https://example.com/x.jpg":                                               "",
		"https://notarchive.org/x.jpg":                                            "",
		"https://coverartarchive.org/release/x/front-500":                         "musicbrainz",
		"https://i.discogs.com/abc.jpeg":                                          "discogs",
		"https://image.tmdb.org/t/p/w500/x.jpg":                                   "tmdb",
	} {
		if got := SourceOfURL(all, url); got != want {
			t.Errorf("SourceOfURL(%s) = %q, want %q", url, got, want)
		}
	}
}
