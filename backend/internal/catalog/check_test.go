package catalog

import (
	"context"
	"testing"
)

// spec: ADD-170
func TestCheckFindsSameEditionAndOtherEditions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.s.Create(ctx, f.owner, solaris()); err != nil {
		t.Fatal(err)
	}
	other := ItemInput{Title: "Solaris", PublishedYear: 1976, Publisher: "Wydawnictwo Literackie",
		Identifiers: []Identifier{{Kind: "isbn10", Value: "83-08-00000-0"}}}
	if _, err := f.s.Create(ctx, f.owner, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Create(ctx, f.owner, ItemInput{Title: "Solaris and other stories"}); err != nil {
		t.Fatal(err)
	}
	got, err := f.s.Check(ctx, f.anna, []string{"9788308049038"}, "Solaris")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Match != "edition" || got[0].Year != 1961 || got[0].State != "have" ||
		got[1].Match != "title" || got[1].Year != 1976 {
		t.Fatalf("check: %+v", got)
	}
	if got[0].People != "Stanisław Lem" || len(got[0].Codes) == 0 {
		t.Errorf("details: %+v", got[0])
	}
	none, _ := f.s.Check(ctx, f.anna, []string{"9780000000002"}, "Lalka")
	if len(none) != 0 {
		t.Errorf("unexpected: %+v", none)
	}
}

func TestSameTitle(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"lalka", "lalka", true}, {"lalka. t. 1", "lalka", true}, {"solaris : powieść", "solaris", true},
		{"solaris and other stories", "solaris", false}, {"lalkarz", "lalka", false}, {"pierwsza dookoła świata", "pierwsza dookoła świata", true},
	} {
		if got := sameTitle(c.a, c.b); got != c.want {
			t.Errorf("sameTitle(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
