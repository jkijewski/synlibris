package lookup

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/secrets"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

// fakeFetcher serves recorded responses; unknown URLs answer 404.
type fakeFetcher struct {
	mu    sync.Mutex
	files map[string]string // URL substring -> testdata file
	calls []string
	block string // URL substring that never answers
}

func (f *fakeFetcher) Get(ctx context.Context, source, url string, _ map[string]string) (int, []byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, url)
	f.mu.Unlock()
	if f.block != "" && strings.Contains(url, f.block) {
		<-ctx.Done()
		return 0, nil, ctx.Err()
	}
	for sub, file := range f.files {
		if strings.Contains(url, sub) {
			b, err := os.ReadFile("testdata/" + file)
			return 200, b, err
		}
	}
	if source == "bn" {
		return 200, []byte(`{"bibs":[]}`), nil
	}
	if source == "eisbn" {
		return 200, []byte(`<ONIXMessage></ONIXMessage>`), nil
	}
	return 404, nil, nil
}

// Post answers like Get, by URL (Hardcover's GraphQL endpoint).
func (f *fakeFetcher) Post(ctx context.Context, source, url string, h map[string]string, _ []byte) (int, []byte, error) {
	return f.Get(ctx, source, url, h)
}

func newService(t *testing.T, f Fetcher) *Service {
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	box, _ := secrets.New(make([]byte, 32))
	return &Service{DB: db, Fetcher: f, Providers: All(), Routing: DefaultRouting(), Box: box, Clock: platform.SystemClock{}}
}

func TestParseBN(t *testing.T) {
	b, _ := os.ReadFile("testdata/bn_9788381962469.json")
	recs, err := parseBN(b)
	if err != nil || len(recs) == 0 {
		t.Fatal(err)
	}
	r := recs[0]
	if r.Title != "Opowieści niesamowite. 5. Z języka polskiego" || r.Publisher != "Państwowy Instytut Wydawniczy" || r.Year != 2021 || r.Language != "pl" {
		t.Errorf("%+v", r)
	}
	if len(r.People) == 0 {
		t.Error("no people")
	}
}

func TestParseEISBN(t *testing.T) {
	b, _ := os.ReadFile("testdata/eisbn_9788381962469.xml")
	recs, err := parseEISBN(b)
	if err != nil || len(recs) != 1 {
		t.Fatal(err)
	}
	r := recs[0]
	if r.Title != "Opowieści niesamowite, t. 5" || r.Subtitle != "z języka polskiego" || r.Pages != 640 || r.Year != 2021 ||
		!strings.HasPrefix(r.Description, "Niniejsza\nedycja") || len(r.CoverURLs) != 1 || len(r.People) != 0 {
		t.Errorf("%+v", r)
	}
}

func TestParseDNBAndBnF(t *testing.T) {
	b, _ := os.ReadFile("testdata/dnb_9783257229530.xml")
	ms, err := parseMARCXML(b)
	if err != nil || len(ms) == 0 {
		t.Fatal(err)
	}
	r := ms[0].toRecord("dnb")
	if r.Title == "" || len(r.People) == 0 || r.Year == 0 || r.Language != "de" {
		t.Errorf("dnb %+v", r)
	}
	b, _ = os.ReadFile("testdata/bnf_9782070612758.xml")
	recs, err := parseBnF(b)
	if err != nil || len(recs) != 1 {
		t.Fatal(err)
	}
	f := recs[0]
	if f.Title != "Le petit prince" || f.People[0].Name != "Antoine de Saint-Exupéry" || f.Publisher != "Gallimard" || f.Pages != 113 ||
		f.Series != "Folio junior" || f.SeriesNumber != "100" || f.Language != "fr" || f.Links["bnf"] != "https://catalogue.bnf.fr/ark:/12148/cb41023439w" {
		t.Errorf("bnf %+v", f)
	}
}

// spec: LKP-030, LKP-040
func TestPolishChainMergesBNAndEISBN(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"bn.org.pl": "bn_9788381962469.json", "e-isbn.pl": "eisbn_9788381962469.xml"}}
	s := newService(t, f)
	r, err := s.Lookup(context.Background(), "9788381962469")
	if err != nil || r.Candidate == nil {
		t.Fatalf("%v %+v", err, r)
	}
	c := r.Candidate
	if c.FieldSources["title"] != "bn" || c.FieldSources["people"] != "bn" || c.FieldSources["description"] != "eisbn" {
		t.Errorf("field sources %+v", c.FieldSources)
	}
	if len(r.CoverURLs) == 0 || !strings.Contains(r.CoverURLs[0], "e-isbn.pl") {
		t.Errorf("cover order %v", r.CoverURLs)
	}
	for _, a := range r.Attempts {
		if a.Source == "googlebooks" && a.Result != "skipped_no_key" {
			t.Errorf("google without key: %+v", a)
		}
	}
	if r.Attempts[0].Source != "bn" {
		t.Errorf("BN not first: %+v", r.Attempts)
	}
	// more about the book: genres (MARC 655), size and binding (LKP-040)
	if len(c.Genres) == 0 || c.Dimensions == "" || c.Binding != "hardback" {
		t.Errorf("genres %v, dimensions %q, binding %q", c.Genres, c.Dimensions, c.Binding)
	}
	// details page
	if c.Price == "" || len(c.Classification) == 0 || len(c.Contents) < 10 || len(c.Notes) == 0 || c.Links["bn"] == "" {
		t.Errorf("details: price %q class %v contents %d notes %v links %v audience %q", c.Price, c.Classification, len(c.Contents), c.Notes, c.Links, c.Audience)
	}
	t.Logf("price %q (%s), class %v, audience %q, origlang %q, illus %q, contents[0] %q, links %v", c.Price, c.FieldSources["price"], c.Classification, c.Audience, c.OriginalLanguage, c.Illustrations, c.Contents[0], c.Links)
	t.Logf("genres %v, subjects %v, dimensions %q (%s), binding %q, place %q", c.Genres, c.Subjects, c.Dimensions, c.FieldSources["dimensions"], c.Binding, c.Place)
}

// spec: LKP-020
func TestRouting(t *testing.T) {
	r := DefaultRouting()
	c, _ := Normalize("9783257229530")
	if r.Chain(c, "")[0] != "dnb" {
		t.Error("978-3 not DNB first")
	}
	c, _ = Normalize("9782070612758")
	if r.Chain(c, "")[0] != "bnf" {
		t.Error("978-2 not BnF first")
	}
	c, _ = Normalize("9780261103573")
	if ch := r.Chain(c, "PL"); ch[0] != "bn" || ch[1] != "eisbn" {
		t.Errorf("home country PL: %v", ch)
	}
	if ch := r.Chain(c, "DE"); ch[0] != "dnb" {
		t.Errorf("home country DE: %v", ch)
	}
	if ch := r.Chain(c, ""); ch[0] != "openlibrary" {
		t.Errorf("automatic: %v", ch)
	}
	if ch := r.SearchChain("FR", ""); ch[0] != "bnf" || len(ch) != len(r.Search) {
		t.Errorf("search FR: %v", ch)
	}
	c, _ = Normalize("9788381962469")
	ch := r.Chain(c, "")
	if ch[0] != "bn" || ch[2] != "openlibrary" {
		t.Errorf("978-83: %v", ch)
	}
}

// spec: LKP-010
func TestInvalidCodeCallsNothing(t *testing.T) {
	f := &fakeFetcher{}
	s := newService(t, f)
	r, _ := s.Lookup(context.Background(), "83-08-00012-5")
	if r.Valid || len(f.calls) != 0 {
		t.Errorf("valid=%v calls=%v", r.Valid, f.calls)
	}
}

// spec: LKP-050
func TestSlowSourceDoesNotBlock(t *testing.T) {
	SourceTimeout = 300 * time.Millisecond
	defer func() { SourceTimeout = 5 * time.Second }()
	f := &fakeFetcher{files: map[string]string{"openlibrary.org/api/books": "ol_9780261103573.json"}, block: "dnb.de"}
	s := newService(t, f)
	start := time.Now()
	r, _ := s.Lookup(context.Background(), "9780261103573")
	if time.Since(start) > SourceTimeout+time.Second || r.Candidate == nil || r.Candidate.Title != "The Fellowship of the Ring" {
		t.Fatalf("took %v, %+v", time.Since(start), r.Candidate)
	}
	if r.Candidate.People[0].Name != "J.R.R. Tolkien" {
		t.Errorf("people %+v", r.Candidate.People)
	}
	var to bool
	for _, a := range r.Attempts {
		if a.Source == "dnb" && a.Result == "timeout" {
			to = true
		}
	}
	if !to {
		t.Errorf("attempts %+v", r.Attempts)
	}
}

// spec: LKP-090
func TestCredentialHiddenAndGoogleUsedWithKey(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"googleapis.com": "googlebooks_9780261103573.json"}}
	s := newService(t, f)
	ctx := context.Background()
	if err := s.SetCredential(ctx, "googlebooks", "AIzaSECRETKEYa3f9"); err != nil {
		t.Fatal(err)
	}
	for _, si := range s.Sources(ctx, true) {
		if si.Name == "googlebooks" && (si.KeyHint != "…a3f9" || !si.Active) {
			t.Errorf("%+v", si)
		}
	}
	for _, si := range s.Sources(ctx, false) {
		if si.KeyHint != "" {
			t.Error("hint shown to member")
		}
	}
	var raw []byte
	s.DB.R.QueryRow(`SELECT secret_enc FROM lookup_credential`).Scan(&raw)
	if strings.Contains(string(raw), "SECRET") {
		t.Error("key stored in clear")
	}
	r, _ := s.Lookup(ctx, "9780261103573")
	if r.Candidate == nil || r.Candidate.Description != "The first part." {
		t.Fatalf("%+v", r.Candidate)
	}
	if err := s.UpdateSource(ctx, "googlebooks", SourceUpdate{Budget: new(900)}); err == nil {
		t.Error("budget above free limit accepted")
	}
	if err := s.UpdateSource(ctx, "googlebooks", SourceUpdate{Budget: new(100)}); err != nil || s.Budget(ctx, "googlebooks") != 100 {
		t.Error("lower budget refused")
	}
}

func newHTTPFetcher(t *testing.T, budget int) *HTTPFetcher {
	db, _ := storagetest.Open(t)
	return &HTTPFetcher{DB: db, Client: http.DefaultClient, Clock: platform.SystemClock{}, Interval: 200 * time.Millisecond,
		Budget: func(string) int { return budget }}
}

// spec: LKP-060, LKP-070
func TestCacheRateLimitAndBudget(t *testing.T) {
	var mu sync.Mutex
	var times []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		times = append(times, time.Now())
		mu.Unlock()
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	f := newHTTPFetcher(t, 3)
	ctx := context.Background()
	for range 2 {
		if st, _, err := f.Get(ctx, "x", srv.URL+"/same", nil); err != nil || st != 200 {
			t.Fatal(err)
		}
	}
	if len(times) != 1 {
		t.Fatalf("cache: source called %d times", len(times))
	}
	f.Get(ctx, "x", srv.URL+"/a", nil)
	f.Get(ctx, "x", srv.URL+"/b", nil)
	for i := 1; i < len(times); i++ {
		if d := times[i].Sub(times[i-1]); d < 190*time.Millisecond {
			t.Errorf("requests %v apart", d)
		}
	}
	if _, _, err := f.Get(ctx, "x", srv.URL+"/c", nil); !errors.Is(err, ErrBudget) {
		t.Errorf("budget not enforced: %v", err)
	}
}

// spec: LKP-080
func TestRetryAfterPausesSource(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	f := newHTTPFetcher(t, 0)
	ctx := context.Background()
	f.Get(ctx, "x", srv.URL+"/a", nil)
	if _, _, err := f.Get(ctx, "x", srv.URL+"/b", nil); !errors.Is(err, ErrPaused) || calls != 1 {
		t.Fatalf("not paused: %v calls=%d", err, calls)
	}
	var until string
	f.DB.R.QueryRow(`SELECT paused_until FROM lookup_source_state WHERE source='x'`).Scan(&until)
	tu, _ := time.Parse(time.RFC3339Nano, until)
	if d := time.Until(tu); d < 110*time.Second || d > 125*time.Second {
		t.Errorf("paused for %v", d)
	}
}

// spec: LKP-110
func TestGuardRefusesPrivateAndUnknownHosts(t *testing.T) {
	g := &Guard{}
	g.SetHosts([]string{"localhost"}, false)
	c := g.Client("SynLibris-test")
	if _, err := c.Get("http://192.168.1.1/cover.jpg"); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("private IP: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	if _, err := c.Get(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("loopback: %v", err)
	}
	g.SetHosts([]string{"localhost"}, true)
	if g.Allowed("localhost") {
		t.Error("offline mode allows hosts")
	}
	g.SetHosts(OpenLibrary{}.Info().Hosts, false)
	for host, want := range map[string]bool{"ia800100.us.archive.org": true, "archive.org": true, "evil.example.org": false,
		"a.b.us.archive.org": false, "us.archive.org": false, "*.us.archive.org": false} {
		if g.Allowed(host) != want {
			t.Errorf("Allowed(%q) = %v", host, !want)
		}
	}
}

func TestWholeLookupStaysWithinBudget(t *testing.T) { // APP-110: answer before the phone gives up
	LookupBudget = 400 * time.Millisecond
	defer func() { LookupBudget = 25 * time.Second }()
	s := newService(t, &fakeFetcher{block: "https://"})
	start := time.Now()
	r, err := s.Lookup(context.Background(), "9780261103573")
	if err != nil || time.Since(start) > 1500*time.Millisecond {
		t.Fatalf("took %v, err %v", time.Since(start), err)
	}
	if r.Candidate != nil || len(r.Attempts) == 0 {
		t.Errorf("result %+v", r)
	}
}

func TestQueuedRequestRespectsDeadline(t *testing.T) {
	f := newHTTPFetcher(t, 100)
	f.sourceLock("bn") <- struct{}{} // another request of the same source is running
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err := f.Get(ctx, "bn", "https://example.org/x", nil)
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("waited %v, err %v", time.Since(start), err)
	}
}

// panickyFetcher fails like a parser bug would, for one source.
type panickyFetcher struct {
	fakeFetcher
	source string
}

func (f *panickyFetcher) Get(ctx context.Context, source, url string, h map[string]string) (int, []byte, error) {
	if source == f.source {
		panic("odd answer")
	}
	return f.fakeFetcher.Get(ctx, source, url, h)
}

// A source that panics is reported as an error; the others still answer and
// the server keeps running.
func TestPanickingSourceIsAnError(t *testing.T) {
	f := &panickyFetcher{fakeFetcher: fakeFetcher{files: map[string]string{"e-isbn.pl": "eisbn_9788381962469.xml"}}, source: "bn"}
	s := newService(t, f)
	r, err := s.Lookup(context.Background(), "9788381962469")
	if err != nil || r.Candidate == nil {
		t.Fatalf("%v %+v", err, r)
	}
	for _, a := range r.Attempts {
		if a.Source == "bn" && (a.Result != "error" || !strings.Contains(a.Detail, "odd answer")) {
			t.Errorf("bn attempt %+v", a)
		}
	}
}
