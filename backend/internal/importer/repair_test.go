package importer

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
)

func isbn(p12 string) string { return p12 + ean13Check(p12) }

// fakeLookup knows some ISBNs and answers title searches.
type fakeLookup struct {
	codes    map[string]lookup.Record
	editions []lookup.Record
	searches []lookup.SearchQuery
}

func (f *fakeLookup) Lookup(_ context.Context, raw string) (*lookup.Result, error) {
	c, _ := lookup.Normalize(raw)
	r, ok := f.codes[c.ISBN13]
	for _, e := range f.editions {
		if !ok && e.Identifiers["isbn13"] == c.ISBN13 {
			r, ok = e, true
		}
	}
	if ok {
		m := lookup.Merge([]lookup.Record{r})
		return &lookup.Result{Code: c, Valid: true, Candidate: &m, Attempts: []lookup.Attempt{{Source: r.Source, Result: "found"}}}, nil
	}
	return &lookup.Result{Code: c, Valid: true, Attempts: []lookup.Attempt{{Source: "bn", Result: "not_found"}}}, nil
}

func (f *fakeLookup) Search(_ context.Context, q lookup.SearchQuery) ([]lookup.Record, []lookup.Attempt, error) {
	f.searches = append(f.searches, q)
	var out []lookup.Record
	for _, r := range f.editions {
		if key(r.Title) == key(q.Title) || len(key(r.Title)) > len(key(q.Title)) && key(r.Title)[:len(key(q.Title))] == key(q.Title) {
			out = append(out, r)
		}
	}
	return out, []lookup.Attempt{{Source: "bn", Result: "found"}}, nil
}

func ed(title, author, isbn13, publisher string, year int) lookup.Record {
	return lookup.Record{Source: "bn", MediaType: "book", Title: title, People: []lookup.Person{{Name: author, Role: "author"}},
		Publisher: publisher, Year: year, Identifiers: map[string]string{"isbn13": isbn13}}
}

// spec: IMP-080 (bad-ISBN repair)
func TestRepairBadISBNs(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	lemA, lemB, lemC := isbn("978830804903"), isbn("978830805111"), isbn("978830806222")
	pratchett := isbn("978837469100")
	other := isbn("978012345678")
	lk := &fakeLookup{
		codes: map[string]lookup.Record{
			lemA:  ed("Solaris", "Lem, Stanisław", lemA, "Wydawnictwo Literackie", 1976),
			other: ed("Gotowanie na parze", "Nowak, Anna", other, "Inne", 2001),
		},
		editions: []lookup.Record{
			ed("Solaris", "Lem, Stanisław", lemA, "Wydawnictwo Literackie", 1976),
			ed("Solaris", "Lem, Stanisław", lemB, "Wydawnictwo Literackie", 2002),
			ed("Solaris", "Lem, Stanisław", lemC, "Agora", 2008),
			ed("Solaris", "Someone Else", isbn("978000000001"), "X", 1999), // same title, other author
			ed("Kolor magii", "Pratchett, Terry", pratchett, "Prószyński", 1994),
			ed("Lalka", "Prus, Bolesław", isbn("978830700001"), "PIW", 1990),
			ed("Lalka", "Prus, Bolesław", isbn("978830700002"), "Ossolineum", 1998),
		},
	}
	f.s.Lookup = lk
	q := f.s.Jobs.(any)
	_ = q
	if _, err := f.db.W.Exec(`INSERT INTO import_batch (id, file_name, format, rows, items, state, created_by, created_at) VALUES ('b1','x.csv','mylibrary',6,6,'running',?,'2026-12-09T10:00:00Z')`, f.owner.UserID); err != nil {
		t.Fatal(err)
	}
	add := func(row int, title, author, publisher string, year int, raw, problem string) string {
		in := catalog.ItemInput{MediaType: "book", Title: title, Publisher: publisher, PublishedYear: year,
			Contributors: []catalog.Contributor{{Name: author, Role: "author"}}}
		if problem == "" {
			c, _ := lookup.Normalize(raw)
			in.Identifiers = []catalog.Identifier{{Kind: "isbn13", Value: c.ISBN13}}
		} else {
			in.Extra, _ = json.Marshal(map[string]string{"import_problem": problem, "import_isbn": raw})
		}
		it, err := f.cat.Create(ctx, f.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.W.Exec(`INSERT INTO import_item (batch_id, item_id, row, created) VALUES ('b1',?,?,1)`, it.ID, row); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	// 1. 918 prefix typed: the 978 form is confirmed by title and author
	typo := add(1, "Solaris", "Stanisław Lem", "", 0, "918"+lemA[3:], "mistyped")
	// 2. one digit wrong (bad check digit), no fix from the digits alone:
	// the edition one typo away wins
	bad := []byte(lemB)
	bad[7] = '0' + (bad[7]-'0'+3)%10
	extra := add(2, "Solaris", "Lem, Stanisław", "", 0, string(bad), "mistyped")
	// 3. unreadable: the only edition by title and author
	unread := add(3, "Kolor magii", "Terry Pratchett", "", 0, "83-74", "unreadable")
	// 4. unreadable, two editions, nothing to choose by: report with both
	unres := add(4, "Lalka", "Bolesław Prus", "", 0, "83-07", "unreadable")
	// 5. a valid ISBN of another book: nothing filled, the right edition proposed
	wrong := add(5, "Solaris", "Stanisław Lem", "Agora", 2008, other, "")
	// 6. unreadable, year and publisher pick the edition
	yp := add(6, "Solaris", "Lem, Stanisław", "Wydawnictwo Literackie", 2002, "83-08", "unreadable")

	run := func(id string) {
		p, _ := json.Marshal(map[string]string{"batch_id": "b1", "item_id": id})
		if err := f.s.Enrich(ctx, p); err != nil {
			t.Fatalf("enrich %s: %v", id, err)
		}
	}
	for _, id := range []string{typo, extra, unread, unres, wrong, yp} {
		run(id)
	}
	hasISBN := func(id, want string) {
		t.Helper()
		it, _ := f.cat.Get(ctx, f.owner, id)
		for _, x := range it.Identifiers {
			if x.Kind == "isbn13" && x.Value == want {
				ex := map[string]any{}
				json.Unmarshal(it.Extra, &ex)
				if _, ok := ex["import_problem"]; ok {
					t.Errorf("%s: import_problem kept", it.Title)
				}
				return
			}
		}
		t.Errorf("%s: identifiers %+v, want %s", it.Title, it.Identifiers, want)
	}
	hasISBN(typo, lemA)
	hasISBN(extra, lemB)
	hasISBN(unread, pratchett)
	hasISBN(yp, lemB)

	w, _ := f.cat.Get(ctx, f.owner, wrong)
	if w.Title != "Solaris" || w.Identifiers[0].Value != other {
		t.Errorf("valid ISBN overwritten: %+v", w.Identifiers)
	}
	if ex := string(w.Extra); ex != "" && ex != "null" && ex != "{}" {
		t.Errorf("filled from another book: %s", ex)
	}

	b, err := f.s.Get(ctx, f.owner, "b1")
	if err != nil {
		t.Fatal(err)
	}
	if b.Repaired != 4 || b.BadISBN != 2 || b.State != "done" {
		t.Errorf("batch: repaired %d bad %d state %s", b.Repaired, b.BadISBN, b.State)
	}
	rep, err := f.s.Report(ctx, f.owner, "b1")
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]ReportRow{}
	for _, r := range rep {
		got[r.Row] = r
	}
	if r := got[1]; r.Outcome != "repaired" || r.How != "typo_fix" {
		t.Errorf("row 1: %+v", r.Repair)
	}
	if r := got[2]; r.Outcome != "repaired" || r.How != "close_isbn" {
		t.Errorf("row 2: %+v", r.Repair)
	}
	if r := got[3]; r.Outcome != "repaired" || r.How != "only_edition" {
		t.Errorf("row 3: %+v", r.Repair)
	}
	if r := got[4]; r.Outcome != "unresolved" || len(r.Candidates) != 2 || r.Authors != "Bolesław Prus" {
		t.Errorf("row 4: %+v %s", r.Repair, r.Authors)
	}
	if r := got[5]; r.Outcome != "proposed" || r.Problem != "other_book" || r.ISBN != lemC || r.CatalogueTitle != "Gotowanie na parze / Nowak, Anna" {
		t.Errorf("row 5: %+v", r.Repair)
	}
	if r := got[6]; r.Outcome != "repaired" || r.How != "year_publisher" {
		t.Errorf("row 6: %+v", r.Repair)
	}
	for _, r := range rep {
		for _, c := range r.Candidates {
			if c.Authors == "Someone Else" {
				t.Error("an edition by another author was offered")
			}
		}
	}

	// recheck runs the report rows again (and only those)
	n := len(lk.searches)
	if b, err = f.s.Recheck(ctx, f.owner, "b1"); err != nil || b.State != "running" {
		t.Fatalf("recheck: %v %+v", err, b)
	}
	var queued int
	f.db.R.QueryRow(`SELECT COUNT(*) FROM platform_job WHERE kind='import_enrich'`).Scan(&queued)
	if queued != 2 {
		t.Errorf("recheck queued %d, want 2 (rows 4 and 5)", queued)
	}
	run(unres)
	run(wrong)
	if len(lk.searches) != n+2 {
		t.Errorf("searches %d", len(lk.searches)-n)
	}
	if b, _ = f.s.Get(ctx, f.owner, "b1"); b.State != "done" || b.BadISBN != 2 {
		t.Errorf("after recheck: %+v", b)
	}
}

func TestOtherBook(t *testing.T) {
	it := &catalog.Item{Title: "Solaris", Contributors: []catalog.Contributor{{Name: "Lem, Stanisław", Role: "author"}}}
	for _, c := range []struct {
		rec  lookup.Record
		want bool
	}{
		{ed("Solaris", "Stanisław Lem", "", "", 0), false},
		{ed("Solaris : powieść", "Lem, S.", "", "", 0), false},
		{ed("Solaris and other stories", "Lem", "", "", 0), false},
		{ed("Cyberiada", "Lem, Stanisław", "", "", 0), false}, // same author: perhaps a translation title
		{ed("Gotowanie na parze", "Nowak, Anna", "", "", 0), true},
	} {
		if got := otherBook(it, c.rec); got != c.want {
			t.Errorf("%q: %v", c.rec.Title, got)
		}
	}
}

// spec: IMP-080 — a far-off edition is only proposed; the owner's Use applies it
func TestRepairProposesFarEditionAndAccept(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	right := isbn("978839215718")
	lk := &fakeLookup{editions: []lookup.Record{ed("Encyklopedia Gdyni", "Sokołowska, Małgorzata", right, "Verbi Causa", 2006)}}
	f.s.Lookup = lk
	f.db.W.Exec(`INSERT INTO import_batch (id, file_name, format, rows, items, state, created_by, created_at) VALUES ('b2','x.csv','mylibrary',1,1,'running',?,'2026-12-09T10:00:00Z')`, f.owner.UserID)
	ex, _ := json.Marshal(map[string]string{"import_problem": "mistyped", "import_isbn": "9788360494266"})
	it, err := f.cat.Create(ctx, f.owner, catalog.ItemInput{MediaType: "book", Title: "Encyklopedia Gdyni", PublishedYear: 2006,
		Contributors: []catalog.Contributor{{Name: "Małgorzata Sokołowska", Role: "author"}}, Extra: ex})
	if err != nil {
		t.Fatal(err)
	}
	f.db.W.Exec(`INSERT INTO import_item (batch_id, item_id, row, created) VALUES ('b2',?,46,1)`, it.ID)
	p, _ := json.Marshal(map[string]string{"batch_id": "b2", "item_id": it.ID})
	if err := f.s.Enrich(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, _ := f.cat.Get(ctx, f.owner, it.ID)
	if len(got.Identifiers) != 0 {
		t.Fatalf("far-off edition applied without asking: %+v", got.Identifiers)
	}
	rep, _ := f.s.Report(ctx, f.owner, "b2")
	if len(rep) != 1 || rep[0].Outcome != "proposed" || rep[0].ISBN != right || rep[0].How != "year_publisher" {
		t.Fatalf("report %+v", rep)
	}
	if _, err := f.s.Accept(ctx, f.owner, "b2", it.ID, "9780000000019"); err == nil {
		t.Fatal("an ISBN not in the report was accepted")
	}
	row, err := f.s.Accept(ctx, f.owner, "b2", it.ID, "")
	if err != nil || row.Outcome != "repaired" || row.How != "accepted" {
		t.Fatalf("accept: %v %+v", err, row)
	}
	got, _ = f.cat.Get(ctx, f.owner, it.ID)
	has := false
	for _, x := range got.Identifiers {
		has = has || (x.Kind == "isbn13" && x.Value == right)
	}
	if !has {
		t.Fatalf("identifiers %+v", got.Identifiers)
	}
	var n int
	f.db.R.QueryRow(`SELECT COUNT(*) FROM platform_job WHERE kind='import_enrich'`).Scan(&n)
	if b, _ := f.s.Get(ctx, f.owner, "b2"); n != 1 || b.State != "running" || b.Repaired != 1 || b.BadISBN != 0 {
		t.Fatalf("jobs %d batch %+v", n, b)
	}
	if _, err := f.s.Accept(ctx, f.owner, "b2", it.ID, ""); err == nil {
		t.Fatal("accepted twice")
	}
}

// A book with no ISBN in the file (Lubimyczytać's exports often have none)
// is looked up by title and author: the only fitting edition is taken, two
// go to the report; a film without a code is left alone.
// spec: IMP-050, IMP-080
func TestNoISBNLookedUpByTitle(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	pratchett := isbn("978837469100")
	f.s.Lookup = &fakeLookup{editions: []lookup.Record{
		ed("Kolor magii", "Pratchett, Terry", pratchett, "Prószyński", 1994),
		ed("Lalka", "Prus, Bolesław", isbn("978830700001"), "PIW", 1990),
		ed("Lalka", "Prus, Bolesław", isbn("978830700002"), "Ossolineum", 1998),
	}}
	if _, err := f.db.W.Exec(`INSERT INTO import_batch (id, file_name, format, rows, items, state, created_by, created_at) VALUES ('b2','lc.csv','lubimyczytac',3,3,'running',?,'2026-12-18T10:00:00Z')`, f.owner.UserID); err != nil {
		t.Fatal(err)
	}
	add := func(row int, media, title, author string) string {
		it, err := f.cat.Create(ctx, f.owner, catalog.ItemInput{MediaType: media, Title: title, Contributors: []catalog.Contributor{{Name: author, Role: "author"}}})
		if err != nil {
			t.Fatal(err)
		}
		f.db.W.Exec(`INSERT INTO import_item (batch_id, item_id, row, created) VALUES ('b2',?,?,1)`, it.ID, row)
		return it.ID
	}
	one, two, film := add(1, "book", "Kolor magii", "Terry Pratchett"), add(2, "book", "Lalka", "Bolesław Prus"), add(3, "dvd", "Rejs", "Marek Piwowski")
	for _, id := range []string{one, two, film} {
		p, _ := json.Marshal(map[string]string{"batch_id": "b2", "item_id": id})
		if err := f.s.Enrich(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	it, _ := f.cat.Get(ctx, f.owner, one)
	if got := firstISBN(it); got != pratchett {
		t.Errorf("only edition not taken: %+v", it.Identifiers)
	}
	if it, _ = f.cat.Get(ctx, f.owner, two); len(it.Identifiers) != 0 {
		t.Errorf("one of two editions taken: %+v", it.Identifiers)
	}
	rep, _ := f.s.Report(ctx, f.owner, "b2")
	if len(rep) != 2 || rep[0].Problem != "missing" || rep[0].Outcome != "repaired" || rep[1].Outcome != "unresolved" || len(rep[1].Candidates) != 2 {
		t.Errorf("report = %+v", rep)
	}
	b, _ := f.s.Get(ctx, f.owner, "b2")
	if b.NoCode != 1 {
		t.Errorf("film without a code: no_code = %d", b.NoCode)
	}
}

func firstISBN(it *catalog.Item) string {
	for _, x := range it.Identifiers {
		if x.Kind == "isbn13" {
			return x.Value
		}
	}
	return ""
}
