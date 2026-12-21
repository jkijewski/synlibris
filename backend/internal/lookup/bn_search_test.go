package lookup

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// pagedBN answers BN title searches in pages, like data.bn.org.pl.
type pagedBN struct {
	pages []string
	calls []string
}

func (f *pagedBN) Get(_ context.Context, _ string, u string, _ map[string]string) (int, []byte, error) {
	f.calls = append(f.calls, u)
	i := len(f.calls) - 1
	if i >= len(f.pages) {
		return 200, []byte(`{"bibs":[]}`), nil
	}
	return 200, []byte(f.pages[i]), nil
}

func bnBib(id int, title, year, publisher string) string {
	return fmt.Sprintf(`{"id":%d,"title":%q,"publicationYear":%q,"publisher":%q,"marc":{"fields":[]}}`, id, title, year, publisher)
}

// spec: ADD-130 — an older edition on a later BN page is still offered
func TestBNSearchReadsLaterPagesAndRanksByTitle(t *testing.T) {
	page1 := `{"nextPage":"https://data.bn.org.pl/api/institutions/bibs.json?title=Lalka&sinceId=2","bibs":[` +
		bnBib(1, "Lalka /", "1994", "Wydawnictwo A") + "," +
		bnBib(2, "Żywa lalka /", "1993", "Harlequin") + "]}"
	page2 := `{"bibs":[` +
		bnBib(3, "Lalka. T. 1 /", "1979", "PIW") + "," +
		bnBib(4, "Lalka. T. 2 /", "1979", "PIW") + "," +
		bnBib(5, "Die Puppe : Roman /", "1954", "Rütten") + "]}"
	f := &pagedBN{pages: []string{page1, page2}}
	recs, err := BN{}.Search(context.Background(), f, SearchQuery{Title: "Lalka"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || !strings.Contains(f.calls[0], "limit=100") || !strings.Contains(f.calls[1], "sinceId=2") {
		t.Fatalf("calls %v", f.calls)
	}
	var got []string
	for _, r := range recs {
		got = append(got, fmt.Sprint(r.Year))
	}
	// "Żywa lalka" and the translation are dropped, the two 1979 volumes are one edition
	if strings.Join(got, ",") != "1994,1979" {
		t.Errorf("years %v (%+v)", got, recs)
	}
}

func TestRankByTitleKeepsAllWhenNothingMatches(t *testing.T) {
	recs := []Record{{Title: "Kukla"}, {Title: "Loutka"}}
	if got := rankByTitle(recs, "Lalka", 60); len(got) != 2 {
		t.Errorf("got %+v", got)
	}
	if got := normTitle("  Lalka :  powieść. T. 1 /"); got != "lalka powieść t 1" {
		t.Errorf("normTitle %q", got)
	}
}
