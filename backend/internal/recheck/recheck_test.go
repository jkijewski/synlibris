package recheck

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/jobs"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

// fakeLookup answers from a table of codes; skip makes BN skipped for now.
type fakeLookup struct {
	recs  map[string]lookup.Record
	skip  bool
	calls []string
}

func (f *fakeLookup) Lookup(_ context.Context, raw string) (*lookup.Result, error) {
	f.calls = append(f.calls, raw)
	res := &lookup.Result{Valid: true}
	if f.skip {
		res.Attempts = append(res.Attempts, lookup.Attempt{Source: "bn", Result: "skipped_budget"})
	}
	r, ok := f.recs[raw]
	if !ok {
		res.Attempts = append(res.Attempts, lookup.Attempt{Source: "openlibrary", Result: "not_found"})
		return res, nil
	}
	res.Attempts = append(res.Attempts, lookup.Attempt{Source: r.Source, Result: "found"})
	m := lookup.Merge([]lookup.Record{r})
	m.Source = r.Source
	res.Candidate = &m
	return res, nil
}

func (f *fakeLookup) LookupCatNo(_ context.Context, catno string, _ mediatype.Family) (*lookup.Result, error) {
	f.calls = append(f.calls, "catno:"+catno)
	return &lookup.Result{Valid: true}, nil
}

type queue struct {
	kinds []string
	at    []time.Time
}

func (q *queue) EnqueueAt(_ context.Context, kind string, _ any, at time.Time) error {
	q.kinds = append(q.kinds, kind)
	q.at = append(q.at, at)
	return nil
}

type fixture struct {
	ctx   context.Context
	c     *clock
	owner identity.Actor
	cat   *catalog.Service
	lk    *fakeLookup
	q     *queue
	s     *Service
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 12, 22, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Owner", "password1")
	us, _ := ids.ListUsers(ctx)
	f := &fixture{ctx: ctx, c: c, owner: identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Owner"}, cat: &catalog.Service{DB: db, Clock: c},
		lk: &fakeLookup{recs: map[string]lookup.Record{}}, q: &queue{}}
	f.s = &Service{DB: db, Clock: c, Catalog: f.cat, Lookup: f.lk, Jobs: f.q}
	return f
}

func (f *fixture) add(t *testing.T, in catalog.ItemInput) *catalog.Item {
	t.Helper()
	it, err := f.cat.Create(f.ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// runAll steps the run until it is done (or limit steps).
func (f *fixture) runAll(t *testing.T, id string, limit int) *Run {
	t.Helper()
	p, _ := json.Marshal(map[string]string{"run_id": id})
	for range limit {
		if err := f.s.Step(f.ctx, p); err != nil {
			t.Fatal(err)
		}
		r, _ := f.s.get(f.ctx, id)
		if r.State != "running" {
			return r
		}
		f.c.t = f.c.t.Add(2 * time.Hour)
	}
	r, _ := f.s.get(f.ctx, id)
	return r
}

const isbn = "9788308049303"

func book() catalog.ItemInput {
	return catalog.ItemInput{MediaType: "book", Title: "Solaris", Publisher: "Old Publisher", Notes: "my note",
		Contributors: []catalog.Contributor{{Name: "Stanisław Lem", Role: "author"}},
		Identifiers:  []catalog.Identifier{{Kind: "isbn13", Value: isbn}},
		Extra:        json.RawMessage(`{"place":"Kraków","import_isbn":"x"}`)}
}

func bnRecord() lookup.Record {
	return lookup.Record{Source: "bn", Title: "Solaris", Subtitle: "powieść", Publisher: "Wydawnictwo Literackie", Year: 2012, Pages: 340,
		Place: "Warszawa", Subjects: []string{"Fantastyka"}, People: []lookup.Person{{Name: "Lem, Stanisław", Role: "author"}},
		Identifiers: map[string]string{"isbn13": isbn, "bn_id": "b123"}, Links: map[string]string{"bn": "https://example.org/bn/b123"}}
}

func TestAppendFillsEmptyFieldsOnly(t *testing.T) {
	f := setup(t)
	it := f.add(t, book())
	f.lk.recs[isbn] = bnRecord()
	run, err := f.s.Start(f.ctx, f.owner, Options{Mode: Append})
	if err != nil || run.Total != 1 || run.State != "running" {
		t.Fatalf("start: %v %+v", err, run)
	}
	r := f.runAll(t, run.ID, 5)
	if r.State != "done" || r.Counts[Updated] != 1 {
		t.Fatalf("run: %+v", r)
	}
	got, _ := f.cat.Get(f.ctx, f.owner, it.ID)
	if got.Publisher != "Old Publisher" || got.Notes != "my note" || got.Contributors[0].Name != "Stanisław Lem" {
		t.Errorf("append changed a filled field: %+v", got)
	}
	if got.Subtitle != "powieść" || got.PublishedYear != 2012 || got.Pages != 340 {
		t.Errorf("append did not fill empty fields: %+v", got)
	}
	ex := map[string]any{}
	_ = json.Unmarshal(got.Extra, &ex)
	if ex["place"] != "Kraków" || ex["import_isbn"] != "x" || ex["subjects"] == nil || ex["links"] == nil {
		t.Errorf("details: %v", ex)
	}
	var bn bool
	for _, id := range got.Identifiers {
		bn = bn || id.Kind == "bn_id"
	}
	if !bn || len(got.Identifiers) != 2 {
		t.Errorf("identifiers: %+v", got.Identifiers)
	}
	// a missing cover is fetched as for a new item
	st, _ := f.s.Status(f.ctx, f.owner)
	if len(st.Results) != 1 || st.Results[0].Result != Updated || st.Results[0].Title != "Solaris" {
		t.Errorf("results: %+v", st.Results)
	}
}

func TestOverwriteKeepsOwnersData(t *testing.T) {
	f := setup(t)
	it := f.add(t, book())
	f.lk.recs[isbn] = bnRecord()
	run, err := f.s.Start(f.ctx, f.owner, Options{Mode: Overwrite, PaceSeconds: 30})
	if err != nil {
		t.Fatal(err)
	}
	f.runAll(t, run.ID, 5)
	got, _ := f.cat.Get(f.ctx, f.owner, it.ID)
	if got.Publisher != "Wydawnictwo Literackie" || got.Contributors[0].Name != "Lem, Stanisław" {
		t.Errorf("overwrite did not replace: %+v", got)
	}
	ex := map[string]any{}
	_ = json.Unmarshal(got.Extra, &ex)
	if ex["place"] != "Warszawa" || ex["import_isbn"] != "x" {
		t.Errorf("details: %v", ex)
	}
	if got.Notes != "my note" || got.MediaType != "book" || len(got.Copies) != 1 {
		t.Errorf("own data touched: %+v", got)
	}
	// field sources say where the new values came from
	src := map[string]string{}
	for _, fs := range got.FieldSources {
		src[fs.Field] = fs.Provider
	}
	if src["publisher"] != "bn" {
		t.Errorf("field sources: %v", src)
	}
}

func TestOtherWorkAndNoCodeChangeNothing(t *testing.T) {
	f := setup(t)
	it := f.add(t, book())
	f.add(t, catalog.ItemInput{MediaType: "book", Title: "Notes by hand", EnteredByHand: true})
	f.lk.recs[isbn] = lookup.Record{Source: "openlibrary", Title: "Cooking with herbs", People: []lookup.Person{{Name: "Jane Smith"}}, Publisher: "X"}
	run, _ := f.s.Start(f.ctx, f.owner, Options{Mode: Overwrite})
	r := f.runAll(t, run.ID, 5)
	if r.Counts[OtherItem] != 1 || r.Counts[NoCode] != 1 {
		t.Fatalf("counts: %+v", r.Counts)
	}
	got, _ := f.cat.Get(f.ctx, f.owner, it.ID)
	if got.Title != "Solaris" || got.Publisher != "Old Publisher" {
		t.Errorf("another work's record was used: %+v", got)
	}
}

func TestSkippedSourcePostponesThenMovesOn(t *testing.T) {
	f := setup(t)
	f.add(t, book())
	f.lk.skip = true // BN's budget is used up; nobody else knows the book
	run, _ := f.s.Start(f.ctx, f.owner, Options{})
	p, _ := json.Marshal(map[string]string{"run_id": run.ID})
	if err := f.s.Step(f.ctx, p); err != nil {
		t.Fatal(err)
	}
	r, _ := f.s.get(f.ctx, run.ID)
	if r.Checked != 0 || !r.Waiting {
		t.Fatalf("not postponed: %+v", r)
	}
	if d := f.q.at[len(f.q.at)-1].Sub(f.c.t); d != RetryAfter {
		t.Errorf("retry in %v, want %v", d, RetryAfter)
	}
	r = f.runAll(t, run.ID, 10)
	if r.State != "done" || r.Counts[NotFound] != 1 || len(f.lk.calls) != MaxRetries+1 {
		t.Errorf("after retries: %+v calls=%d", r, len(f.lk.calls))
	}
}

func TestScopesAndControl(t *testing.T) {
	f := setup(t)
	a := f.add(t, book())
	f.add(t, catalog.ItemInput{MediaType: "cd", Title: "Kind of Blue"})
	f.add(t, catalog.ItemInput{MediaType: "book", Title: "Dune"})
	run, err := f.s.Start(f.ctx, f.owner, Options{Scope: "selected", ItemIDs: []string{a.ID, a.ID, "nope"}})
	if err != nil || run.Total != 1 {
		t.Fatalf("selected: %v %+v", err, run)
	}
	if _, err := f.s.Start(f.ctx, f.owner, Options{}); err == nil {
		t.Error("a second run started")
	}
	if r, err := f.s.Control(f.ctx, f.owner, "pause"); err != nil || r.State != "paused" {
		t.Fatalf("pause: %v %+v", err, r)
	}
	p, _ := json.Marshal(map[string]string{"run_id": run.ID})
	_ = f.s.Step(f.ctx, p)
	if len(f.lk.calls) != 0 {
		t.Error("a paused run looked up an item")
	}
	if r, _ := f.s.Control(f.ctx, f.owner, "cancel"); r.State != "cancelled" {
		t.Fatalf("cancel: %+v", r)
	}
	run, err = f.s.Start(f.ctx, f.owner, Options{Scope: "filter", Filter: Filter{Media: "family:book"}})
	if err != nil || run.Total != 2 || run.ScopeNote != "book" {
		t.Fatalf("filter: %v %+v", err, run)
	}
	f.s.Control(f.ctx, f.owner, "cancel")
	run, err = f.s.Start(f.ctx, f.owner, Options{Scope: "all"})
	if err != nil || run.Total != 3 {
		t.Fatalf("all: %v %+v", err, run)
	}
	member := identity.Actor{UserID: "m", Role: "member"}
	if _, err := f.s.Start(f.ctx, member, Options{}); err == nil {
		t.Error("a member started a run")
	}
	if _, err := f.s.Start(f.ctx, f.owner, Options{Mode: "replace"}); err == nil {
		t.Error("unknown mode accepted")
	}
}

func TestResumeStopsTheOldChain(t *testing.T) {
	f := setup(t)
	f.add(t, book())
	f.add(t, catalog.ItemInput{MediaType: "book", Title: "Dune"})
	run, _ := f.s.Start(f.ctx, f.owner, Options{})
	old, _ := json.Marshal(jobs.Step{RunID: run.ID}) // queued at start, generation 0
	f.s.Control(f.ctx, f.owner, "pause")
	f.s.Control(f.ctx, f.owner, "resume") // queues generation 1
	if err := f.s.Step(f.ctx, old); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.s.get(f.ctx, run.ID); r.Checked != 0 {
		t.Fatalf("the step queued before the pause still ran: %+v", r)
	}
	cur, _ := json.Marshal(jobs.Step{RunID: run.ID, Gen: 1})
	if err := f.s.Step(f.ctx, cur); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.s.get(f.ctx, run.ID); r.Checked != 1 {
		t.Fatalf("the new chain did not run: %+v", r)
	}
}

func TestStatusRestartsALostChain(t *testing.T) {
	f := setup(t)
	q := jobs.New(f.s.DB, f.c, slog.New(slog.DiscardHandler))
	f.s.Jobs = q
	f.add(t, book())
	run, _ := f.s.Start(f.ctx, f.owner, Options{})
	count := func() (n int) {
		f.s.DB.R.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM platform_job WHERE kind=? AND state='queued'`, JobKind).Scan(&n)
		return
	}
	f.s.Status(f.ctx, f.owner)
	if n := count(); n != 1 {
		t.Fatalf("a healthy run got %d queued steps, want 1", n)
	}
	// the queue gave the step up
	f.s.DB.W.ExecContext(f.ctx, `UPDATE platform_job SET state='failed' WHERE kind=?`, JobKind)
	f.s.Status(f.ctx, f.owner)
	if n := count(); n != 1 {
		t.Fatalf("lost chain not restarted: %d queued", n)
	}
	var gen int
	f.s.DB.R.QueryRowContext(f.ctx, `SELECT gen FROM recheck_run WHERE id=?`, run.ID).Scan(&gen)
	if gen != 1 {
		t.Errorf("gen %d, want 1", gen)
	}
}
