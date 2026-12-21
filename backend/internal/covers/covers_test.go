package covers

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/media"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

type fakeLookup struct{ calls []string }

func (f *fakeLookup) LookupFrom(_ context.Context, raw, source string) (*lookup.Result, error) {
	f.calls = append(f.calls, source+":"+raw)
	if source == "googlebooks" {
		return &lookup.Result{Attempts: []lookup.Attempt{{Source: source, Result: "skipped_no_key"}}}, nil
	}
	return &lookup.Result{Attempts: []lookup.Attempt{{Source: source, Result: "not_found"}}}, nil
}

// EnrichFrom: TMDB, fanart.tv and TheAudioDB have no key in the tests,
// except "theaudiodb", which has a cover for the test record.
func (f *fakeLookup) EnrichFrom(_ context.Context, source string, m lookup.Merged) (*lookup.Result, error) {
	f.calls = append(f.calls, source+":"+m.Identifiers["ean"]+m.Title)
	if source == "theaudiodb" && m.Identifiers["ean"] != "" {
		return &lookup.Result{Attempts: []lookup.Attempt{{Source: source, Result: "found"}},
			CoverURLs: []string{"https://r2.theaudiodb.com/images/media/album/thumb/x.jpg"}}, nil
	}
	return &lookup.Result{Attempts: []lookup.Attempt{{Source: source, Result: "skipped_no_key"}}}, nil
}

type fakeFetch struct {
	img   []byte
	calls []string
}

func (f *fakeFetch) Download(_ context.Context, source, u string) (int, []byte, error) {
	f.calls = append(f.calls, source)
	if u == "https://covers.openlibrary.org/b/isbn/9780141439518-L.jpg?default=false" || u == "https://r2.theaudiodb.com/images/media/album/thumb/x.jpg" {
		return 200, f.img, nil
	}
	return 404, nil, nil
}

func (f *fakeFetch) DownloadCached(ctx context.Context, source, u string) (int, []byte, time.Duration, error) {
	st, b, err := f.Download(ctx, source, u)
	return st, b, 24 * time.Hour, err
}

type queue struct{ steps []time.Time }

func (q *queue) EnqueueAt(_ context.Context, _ string, _ any, at time.Time) error {
	q.steps = append(q.steps, at)
	return nil
}

func jpeg(t *testing.T) []byte { return jpegSized(t, 400, 600) }

func jpegSized(t *testing.T, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	b, err := media.EncodeJPEG(img, 80)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRunFetchesMissingCoversOnly(t *testing.T) {
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Owner", "password1")
	us, _ := ids.ListUsers(ctx)
	owner := identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Owner"}
	cat := &catalog.Service{DB: db, Clock: c}
	add := func(title, isbn string) string {
		in := catalog.ItemInput{MediaType: "book", Title: title}
		if isbn != "" {
			in.Identifiers = []catalog.Identifier{{Kind: "isbn13", Value: isbn}}
		}
		it, err := cat.Create(ctx, owner, in)
		if err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	found := add("Pride and Prejudice", "978-0-14-143951-8")
	missing := add("Lalka", "978-83-240-0000-0")
	noISBN := add("Old notebook", "")
	own := add("Has a photo", "978-0-14-143951-8")
	if err := cat.SetCover(ctx, owner, own, "covers/aa/bb/x.jpg", "own_photo"); err != nil {
		t.Fatal(err)
	}

	lk, fe, q := &fakeLookup{}, &fakeFetch{img: jpeg(t)}, &queue{}
	s := &Service{DB: db, Clock: c, Catalog: cat, Lookup: lk, Fetch: fe, Media: &media.Store{Root: t.TempDir()}, Jobs: q}
	run, err := s.Start(ctx, owner, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if run.Total != 3 || run.Options.PaceSeconds != DefaultPace {
		t.Fatalf("run %+v", run)
	}
	if _, err := s.Start(ctx, owner, Options{}); err == nil {
		t.Fatal("second run started")
	}
	payload, _ := json.Marshal(map[string]string{"run_id": run.ID})
	for range 5 {
		if err := s.Step(ctx, payload); err != nil {
			t.Fatal(err)
		}
	}
	st, err := s.Status(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	r := st.Run
	if r.State != "done" || r.Checked != 3 || r.Found != 1 || r.FoundBy["openlibrary"] != 1 || st.Missing != 2 {
		t.Fatalf("status %+v run %+v", st, r)
	}
	if r.Skipped["googlebooks"] != "no key" {
		t.Fatalf("skipped %v", r.Skipped)
	}
	// pace: each step queues the next one a minute later
	if len(q.steps) < 4 || q.steps[1].Sub(c.t) != time.Minute {
		t.Fatalf("steps %v", q.steps)
	}
	it, _ := cat.Get(ctx, owner, found)
	if !it.HasCover || it.CoverLicence == nil || it.CoverLicence.Class != "private" || it.CoverLicence.SourceURL != "https://openlibrary.org/isbn/9780141439518" {
		t.Fatalf("cover %+v %+v", it.HasCover, it.CoverLicence)
	}
	// LKP-150: where the cover came from, when, and its licence are stored
	if it.CoverLicence.ImageURL != "https://covers.openlibrary.org/b/isbn/9780141439518-L.jpg?default=false" || it.CoverLicence.FetchedAt == "" {
		t.Fatalf("stored origin %+v", it.CoverLicence)
	}
	var class, note string
	db.R.QueryRow(`SELECT cover_licence_class, cover_licence_note FROM catalog_item WHERE id=?`, found).Scan(&class, &note)
	if class != "private" || !strings.Contains(note, "Open Library") {
		t.Fatalf("stored licence %q %q", class, note)
	}
	it, _ = cat.Get(ctx, owner, own)
	if it.CoverLicence.Class != "own" {
		t.Fatalf("own photo replaced or wrong licence: %+v", it.CoverLicence)
	}
	// Polish ISBN tried e-ISBN first; the Open Library limiter key was used
	if lk.calls[0] != "googlebooks:9780141439518" && lk.calls[0] != "eisbn:9788324000000" {
		t.Fatalf("lookup calls %v", lk.calls)
	}
	usedOL := false
	for _, k := range fe.calls {
		usedOL = usedOL || k == OLCovers
	}
	if !usedOL {
		t.Fatalf("download keys %v", fe.calls)
	}
	// checked items are skipped by the next run, unless asked
	run2, err := s.Start(ctx, owner, Options{})
	if err != nil || run2.Total != 0 {
		t.Fatalf("second run %+v %v", run2, err)
	}
	s.Step(ctx, mustJSON(run2.ID))
	run3, err := s.Start(ctx, owner, Options{IncludeChecked: true, PaceSeconds: 10})
	if err != nil || run3.Total != 2 {
		t.Fatalf("include checked %+v %v", run3, err)
	}
	if _, err := s.Control(ctx, owner, "pause"); err != nil {
		t.Fatal(err)
	}
	s.Step(ctx, mustJSON(run3.ID)) // paused: nothing happens
	r3, _ := s.get(ctx, run3.ID)
	if r3.Checked != 0 || r3.State != "paused" {
		t.Fatalf("paused run moved: %+v", r3)
	}
	if r3, _ = s.Control(ctx, owner, "cancel"); r3.State != "cancelled" {
		t.Fatalf("cancel %+v", r3)
	}
	_ = missing
	_ = noISBN
	if _, err := s.Start(ctx, identity.Actor{Role: "member"}, Options{}); err == nil {
		t.Fatal("member started a run")
	}
	if _, err := s.Start(ctx, owner, Options{PaceSeconds: 2}); err == nil {
		t.Fatal("too fast pace accepted")
	}
}

func mustJSON(id string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"run_id": id})
	return b
}

// spec: LKP-160 — a record without a cover gets one from a source that
// completes candidates (TheAudioDB), asked with the item's barcode; the
// sources without a key are skipped for now.
func TestRunAsksEnrichersForRecords(t *testing.T) {
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Owner", "password1")
	us, _ := ids.ListUsers(ctx)
	owner := identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Owner"}
	cat := &catalog.Service{DB: db, Clock: c}
	it, err := cat.Create(ctx, owner, catalog.ItemInput{MediaType: "cd", Title: "Meddle", Identifiers: []catalog.Identifier{{Kind: "ean", Value: "5099902894225"}}})
	if err != nil {
		t.Fatal(err)
	}
	lk, fe := &fakeLookup{}, &fakeFetch{img: jpeg(t)}
	s := &Service{DB: db, Clock: c, Catalog: cat, Lookup: lk, Fetch: fe, Media: &media.Store{Root: t.TempDir()}, Jobs: &queue{}}
	src, skipped, err := s.item(ctx, it.ID, c.t)
	if err != nil || src != "theaudiodb" {
		t.Fatalf("source %q skipped %v err %v calls %v", src, skipped, err, lk.calls)
	}
	if !slices.Contains(lk.calls, "theaudiodb:5099902894225Meddle") {
		t.Errorf("calls %v", lk.calls)
	}
	got, _ := cat.Get(ctx, owner, it.ID)
	if got.CoverSource != "theaudiodb" || got.CoverLicence == nil || got.CoverLicence.Class != "private" || !strings.Contains(got.CoverLicence.Note, "TheAudioDB") {
		t.Fatalf("cover %+v", got.CoverLicence)
	}
}

// A source's note on the run screen counts errors and goes away once the
// source answers normally again.
func TestRunNoteCountsErrors(t *testing.T) {
	if got := countErrors(""); got != "1 error, retried later" {
		t.Errorf("first: %q", got)
	}
	if got := countErrors("1 error, retried later"); got != "2 errors, retried later" {
		t.Errorf("second: %q", got)
	}
	if got := countErrors("daily budget used"); got != "1 error, retried later" {
		t.Errorf("after another note: %q", got)
	}
}

// A small cover (a source's 128 px preview) is replaced by a clearly bigger
// one; the old file goes. A cover no bigger is kept.
func TestRunReplacesSmallCover(t *testing.T) {
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Owner", "password1")
	us, _ := ids.ListUsers(ctx)
	owner := identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Owner"}
	cat := &catalog.Service{DB: db, Clock: c}
	store := &media.Store{Root: t.TempDir()}
	add := func(title string, w, h int) (string, string) {
		it, err := cat.Create(ctx, owner, catalog.ItemInput{MediaType: "book", Title: title,
			Identifiers: []catalog.Identifier{{Kind: "isbn13", Value: "978-0-14-143951-8"}}})
		if err != nil {
			t.Fatal(err)
		}
		rel, err := store.Save(jpegSized(t, w, h))
		if err != nil {
			t.Fatal(err)
		}
		if err := cat.SetCover(ctx, owner, it.ID, rel, "googlebooks"); err != nil {
			t.Fatal(err)
		}
		return it.ID, rel
	}
	small, oldRel := add("Small preview", 128, 182)
	good, goodRel := add("Good cover", 600, 900)

	fe := &fakeFetch{img: jpegSized(t, 800, 1200)}
	s := &Service{DB: db, Clock: c, Catalog: cat, Lookup: &fakeLookup{}, Fetch: fe, Media: store, Jobs: &queue{}}
	run, err := s.Start(ctx, owner, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if run.Total != 1 {
		t.Fatalf("only the small cover is chosen: %+v", run)
	}
	for range 3 {
		if err := s.Step(ctx, mustJSON(run.ID)); err != nil {
			t.Fatal(err)
		}
	}
	var path string
	var px int
	db.R.QueryRow(`SELECT cover_path, cover_px FROM catalog_item WHERE id=?`, small).Scan(&path, &px)
	if path == oldRel || px != 1200 {
		t.Fatalf("small cover not replaced: %s %d", path, px)
	}
	if p, _ := store.Path(oldRel, false); fileExists(p) {
		t.Fatal("old small cover file kept")
	}
	db.R.QueryRow(`SELECT cover_path FROM catalog_item WHERE id=?`, good).Scan(&path)
	if path != goodRel {
		t.Fatal("good cover replaced")
	}

	// nothing bigger: the small cover stays
	small2, old2 := add("Only small anywhere", 128, 182)
	_ = small2
	fe.img = jpegSized(t, 140, 200)
	db.W.Exec(`UPDATE cover_fetch_run SET state='done'`)
	run, err = s.Start(ctx, owner, Options{IncludeChecked: true})
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		s.Step(ctx, mustJSON(run.ID))
	}
	db.R.QueryRow(`SELECT cover_path FROM catalog_item WHERE id=?`, small2).Scan(&path)
	if path != old2 {
		t.Fatal("small cover replaced by one no bigger")
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
