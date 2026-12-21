package lookup

import (
	"context"
	"os"
	"slices"
	"testing"
)

// A Polish shop EAN (GS1 590) that is not an ISBN still reaches BN; the home
// country's sources are added after the music/film sources.
func TestEANRoutesToNationalCatalogue(t *testing.T) {
	r := DefaultRouting()
	c, ok := Normalize("5901234123457")
	if !ok || c.Class != "music_or_film" {
		t.Fatalf("normalize: %+v %v", c, ok)
	}
	got := r.Chain(c, "")
	if !slices.Contains(got, "bn") || got[0] == "bn" {
		t.Fatalf("590 chain = %v, want music/film sources then bn", got)
	}
	c2, _ := Normalize("4006381333931") // German EAN
	if got := r.Chain(c2, "PL"); !slices.Contains(got, "dnb") || !slices.Contains(got, "bn") || !slices.Contains(got, "eisbn") {
		t.Fatalf("DE EAN with PL home = %v", got)
	}
}

// spec: LKP-030 — nothing in the routed chain: every other source is asked.
func TestFallbackAsksEveryOtherSource(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"bn.org.pl": "bn_9788381962469.json"}}
	s := newService(t, f)
	r, err := s.Lookup(context.Background(), "4006381333931") // German EAN: DNB, BnF first
	if err != nil || r.Candidate == nil {
		t.Fatalf("%v %+v", err, r)
	}
	var asked []string
	for _, a := range r.Attempts {
		asked = append(asked, a.Source)
	}
	if asked[0] == "bn" || !slices.Contains(asked, "bn") || !slices.Contains(asked, "openlibrary") {
		t.Errorf("attempts %v", asked)
	}
	if r.Candidate.FieldSources["title"] != "bn" {
		t.Errorf("title from %q", r.Candidate.FieldSources["title"])
	}
}

func TestMARCBinding(t *testing.T) {
	for q, want := range map[string]string{"(oprawa twarda) :": "hardback", "(oprawa miękka)": "paperback", "(Pb.)": "", "(pbk.)": "paperback", "(br.)": "paperback", "": ""} {
		if got := marcBinding(q); got != want {
			t.Errorf("%q = %q, want %q", q, got, want)
		}
	}
}

func TestMARCRolesSkipPublisher(t *testing.T) {
	m := marcRecord{Control: map[string]string{}, Fields: []marcField{
		{Tag: "245", Subs: [][2]string{{"a", "X /"}}},
		{Tag: "100", Subs: [][2]string{{"a", "Bruce, Peter"}}},
		{Tag: "700", Subs: [][2]string{{"a", "Knox-Johnston, Robin"}, {"e", "Wstęp"}}},
		{Tag: "710", Subs: [][2]string{{"a", "Oficyna Wydawnicza Alma-Press"}, {"e", "Wydawca"}, {"4", "pbl"}}},
	}}
	r := m.toRecord("bn")
	if len(r.People) != 2 || r.People[1].Role != "introduction" {
		t.Errorf("%+v", r.People)
	}
}

func TestParseNDL(t *testing.T) {
	b, _ := os.ReadFile("testdata/ndl_9784101010014.xml")
	recs, err := parseNDL(b)
	if err != nil || len(recs) == 0 {
		t.Fatal(err)
	}
	r := recs[0]
	if r.Title != "吾輩は猫である" || r.People[0].Name != "夏目 漱石" || r.Publisher != "新潮社" || r.Year != 2003 || r.Identifiers["isbn13"] != "9784101010014" || r.Links["ndl"] == "" {
		t.Errorf("%+v", r)
	}
}

// Every routed source exists, and every country's sources too.
func TestRoutingNamesKnownSources(t *testing.T) {
	known := map[string]bool{}
	for _, p := range All() {
		known[p.Info().Name] = true
	}
	r := DefaultRouting()
	for _, g := range r.Groups {
		for _, s := range g.Chain {
			if !known[s] {
				t.Errorf("group %s: unknown %s", g.Prefix, s)
			}
		}
	}
	for _, c := range r.Countries {
		for _, s := range c.Sources {
			if !known[s] {
				t.Errorf("country %s: unknown %s", c.Code, s)
			}
		}
	}
}

func TestNonSorting(t *testing.T) {
	if got := nonSorting("<<Der>> Vorleser"); got != "Der Vorleser" {
		t.Error(got)
	}
}
