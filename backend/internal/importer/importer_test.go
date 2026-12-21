package importer

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/jobs"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/storage"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { c.t = c.t.Add(time.Second); return c.t }

// spec: IMP-060
func TestCleanUp(t *testing.T) {
	for in, want := range map[string]string{
		"Fabryka SĹ‚Ăłw": "Fabryka Słów",
		"Zażółć gęślą":   "Zażółć gęślą",
		"KĂ¶nigsberg":    "Königsberg",
	} {
		if got := FixMojibake(in); got != want {
			t.Errorf("FixMojibake(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string][2]string{
		"Anatomia człowieka : narząd ruchu /": {"Anatomia człowieka", "narząd ruchu"},
		"Poradnik [KSIĄŻKA]":                  {"Poradnik", ""},
		"Antropomotoryka (Polish Edition)":    {"Antropomotoryka", ""},
		"Dzieła [t. 2]":                       {"Dzieła [t. 2]", ""},
	} {
		if a, b := CleanTitle(in); a != want[0] || b != want[1] {
			t.Errorf("CleanTitle(%q) = %q, %q", in, a, b)
		}
	}
	for in, want := range map[string]string{
		"Bellona Bellona":                                "Bellona",
		"Wydawnictwo Bosz Wydawnictwo Bosz":              "Wydawnictwo Bosz",
		`Wydawnictwo Bosz "Bosz"`:                        "Wydawnictwo Bosz",
		"Wydawnictwo Illuminatio Illuminatio":            "Wydawnictwo Illuminatio",
		"Nowe Wydawnictwo Polskie.  Nowe Wydaw. Polskie": "Nowe Wydawnictwo Polskie",
		"PZWL": "PZWL",
	} {
		if got := CleanPublisher(in); got != want {
			t.Errorf("CleanPublisher(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]int{"2003": 2003, "01/01/2019": 2019, "2010-05-01": 2010, "[ca 1990]": 1990, "": 0} {
		if Year(in) != want {
			t.Errorf("Year(%q) = %d", in, Year(in))
		}
	}
	if CleanPublisher("Brand: Wiley") != "Wiley" {
		t.Error("brand prefix")
	}
	tb := &Table{Header: []string{"Title", "Authors"}, Rows: [][]string{{"Faceci w gumofilcach (Kroniki Jakuba Wędrowycza, #10)", "Andrzej Pilipiuk"},
		{"Michnikowszczyzna - A. RafaĹ Ziemkiewicz [KSIÄĹťKA]", "Rafał Ziemkiewicz"}, {"Cham", "X"}}}
	format, m := DetectMapping(tb, "mylibrary.csv")
	rs := Build(tb, m, format)
	if rs[0].Title != "Faceci w gumofilcach" || rs[0].Series != "Kroniki Jakuba Wędrowycza" || rs[0].SeriesNumber != "10" {
		t.Errorf("series in title: %+v", rs[0])
	}
	if rs[1].Title != "Michnikowszczyzna" {
		t.Errorf("shop title: %q", rs[1].Title)
	}
	v := Vocab{}
	v.AddText("Fabryka Słów")
	if got := v.Repair("Fabryka SĹĂlw"); got != "Fabryka Słów" {
		t.Errorf("lossy mojibake: %q", got)
	}
	if Pages("0") != 0 || Pages("338") != 338 {
		t.Error("pages")
	}
}

// spec: IMP-050
func TestCheckCode(t *testing.T) {
	if c := CheckCode("978-83-89227-84-3"); c.Code == nil || c.Code.ISBN13 != "9788389227843" {
		t.Errorf("hyphenated: %+v", c)
	}
	if c := CheckCode("8387730610"); c.Code == nil || c.Code.ISBN13 == "" {
		t.Errorf("isbn-10: %+v", c)
	}
	if c := CheckCode("9188370208486"); c.Problem != "mistyped" || c.Suggestion != "9788370208486" {
		t.Errorf("918 prefix: %+v", c)
	}
	if c := CheckCode("9788380112231"); c.Problem != "mistyped" || c.Suggestion != "" {
		t.Errorf("check digit: %+v", c)
	}
	if c := CheckCode("5901234123457"); c.Problem != "not_a_book" {
		t.Errorf("ean: %+v", c)
	}
}

type fx struct {
	s     *Service
	cat   *catalog.Service
	owner identity.Actor
	db    *storage.DB
}

func setup(t *testing.T) *fx {
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Owner", "password1")
	us, _ := ids.ListUsers(ctx)
	q := jobs.New(db, c, nil)
	cat := &catalog.Service{DB: db, Clock: c, Jobs: q}
	return &fx{s: &Service{DB: db, Clock: c, Catalog: cat, Jobs: q}, cat: cat, db: db,
		owner: identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Owner"}}
}

func fixture(t *testing.T) []byte {
	b, err := os.ReadFile("testdata/mylibrary_synthetic.csv")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// spec: IMP-010, IMP-020, IMP-030, IMP-040
func TestImportDryRunCommitUndo(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	// already in the library: Żeglowanie's correct ISBN is not, Solaris is
	if _, err := f.cat.Create(ctx, f.owner, catalog.ItemInput{MediaType: "book", Title: "Księga",
		Identifiers: []catalog.Identifier{{Kind: "isbn13", Value: "9788308000120"}}}); err != nil {
		t.Fatal(err)
	}
	p, err := f.s.Upload(ctx, f.owner, "export.csv", fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != "mylibrary" || p.Total != 10 || len(p.Rows) != 10 {
		t.Fatalf("format %s total %d", p.Format, p.Total)
	}
	r := p.Rows
	if r[0].Title != "Solaris" || r[0].Publisher != "Wydawnictwo Literackie" || !r[0].Read || r[0].ISBN != "9788308049037" {
		t.Errorf("row 1: %+v", r[0])
	}
	if r[1].Title != "Fabryka Słów" || r[1].Subtitle != "opowiadania" || len(r[1].Authors) != 2 || r[1].Year != 2010 {
		t.Errorf("row 2: %+v", r[1])
	}
	if r[3].Series != "Biblioteka Przykładów" || r[3].SeriesNumber != "3" || r[3].Pages != 0 || r[3].Year != 2019 {
		t.Errorf("row 4: %+v", r[3])
	}
	if len(p.Existing) != 1 || p.Existing[0].Row != 4 {
		t.Errorf("existing: %+v", p.Existing)
	}
	if len(p.Duplicates) != 1 || len(p.Duplicates[0]) != 2 || p.Duplicates[0][0] != 1 || p.Duplicates[0][1] != 3 {
		t.Errorf("duplicates: %+v", p.Duplicates)
	}
	probs := map[int]string{}
	for _, x := range p.Problems {
		probs[x.Row] = x.Problem + ":" + x.Suggestion
	}
	if probs[5] != "mistyped:9780000000019" || probs[6] != "mistyped:" || probs[10] != "not_a_book:" || len(probs) != 3 {
		t.Errorf("problems: %v", probs)
	}
	// commit: duplicates as one item, accept the 918 fix, skip existing
	b, err := f.s.Commit(ctx, f.owner, p.Token, nil, Decisions{Duplicates: "one", AcceptFixes: []int{5}})
	if err != nil {
		t.Fatal(err)
	}
	if b.Items != 8 || b.State != "running" || b.Waiting != 8 {
		t.Errorf("batch: %+v", b)
	}
	var n int
	f.db.R.QueryRow(`SELECT COUNT(*) FROM catalog_item WHERE deleted_at IS NULL`).Scan(&n)
	if n != 9 {
		t.Errorf("items in library = %d, want 9", n)
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM catalog_identifier WHERE value='9780000000019'`).Scan(&n)
	if n != 1 { // the corrected Żeglowanie row
		t.Errorf("accepted fix not applied: %d", n)
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM reading_mark WHERE status='read'`).Scan(&n)
	if n != 1 {
		t.Errorf("read marks = %d", n)
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM platform_job WHERE kind='import_enrich'`).Scan(&n)
	if n != 8 {
		t.Errorf("enrich jobs = %d", n)
	}
	// pause drops queued lookups; resume queues them again
	if b, _ = f.s.Pause(ctx, f.owner, b.ID); b.State != "paused" {
		t.Error("pause")
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM platform_job WHERE kind='import_enrich'`).Scan(&n)
	if n != 0 {
		t.Errorf("jobs after pause = %d", n)
	}
	if b, _ = f.s.Resume(ctx, f.owner, b.ID); b.State != "running" {
		t.Error("resume")
	}
	// undo removes the batch only
	if b, err = f.s.Undo(ctx, f.owner, b.ID); err != nil || b.State != "undone" {
		t.Fatalf("undo: %v %+v", err, b)
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM catalog_item WHERE deleted_at IS NULL`).Scan(&n)
	if n != 1 {
		t.Errorf("items after undo = %d, want 1", n)
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM platform_job WHERE kind='import_enrich'`).Scan(&n)
	if n != 0 {
		t.Errorf("jobs after undo = %d", n)
	}
}

// spec: IMP-090
func TestFillNationalLetters(t *testing.T) {
	it := &catalog.Item{Title: "Dluga droga", Publisher: "Wydawnictwo", Contributors: []catalog.Contributor{{Name: "Jan Kowalski", Role: "author"}},
		Extra: json.RawMessage(`{"subjects":["Morze"]}`)}
	c := &lookup.Merged{Record: lookup.Record{Source: "bn", Title: "Długa droga", Publisher: "Inne Wydawnictwo", Year: 2001,
		People: []lookup.Person{{Name: "Kowalski, Jan", Role: "author"}}, Subjects: []string{"morze", "Żeglarstwo"}, Place: "Gdynia"}}
	p, ok := fill(it, c)
	if !ok || p.Title == nil || *p.Title != "Długa droga" {
		t.Errorf("title not taken: %+v", p.Title)
	}
	if p.Publisher != nil {
		t.Error("a different publisher must not overwrite the imported one")
	}
	if p.PublishedYear == nil || *p.PublishedYear != 2001 {
		t.Error("missing year not filled")
	}
	var ex map[string]any
	json.Unmarshal(*p.Extra, &ex)
	if s := ex["subjects"].([]any); len(s) != 2 || ex["place"] != "Gdynia" {
		t.Errorf("extra: %v", ex)
	}
	it2 := &catalog.Item{Title: "Władca"}
	if p, _ := fill(it2, &lookup.Merged{Record: lookup.Record{Title: "Wladca"}}); p.Title != nil {
		t.Error("a correct spelling was replaced by one without national letters")
	}
}
