package lookup

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/diag"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/secrets"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// SourceTimeout is the per-source time limit (LKP-050). A variable for tests.
var SourceTimeout = 5 * time.Second

// LookupBudget caps a whole code lookup, the fallback to every other source
// included, so the answer reaches the phone within its 30 s request limit
// (APP-110); sources still running then count as "timeout" and what was
// found so far is returned. A variable for tests.
var LookupBudget = 25 * time.Second

// timeoutOf is SourceTimeout, or longer for a known slow source (NDL).
func timeoutOf(p Provider) time.Duration {
	if t := p.Info().Timeout; t > SourceTimeout && SourceTimeout >= 5*time.Second {
		return t
	}
	return SourceTimeout
}

var reHTTP = regexp.MustCompile(`HTTP \d{3}`)

// Service runs lookups over the provider chain.
type Service struct {
	DB        *storage.DB
	Fetcher   Fetcher
	Providers []Provider
	Routing   Routing
	Box       *secrets.Box
	Clock     platform.Clock
	Guard     *Guard                            // updated when sources change; may be nil in tests
	UsedToday func(context.Context, string) int // may be nil
	// HomeCountry reports "Most of my collection comes from" (LKP-020): a
	// country code from Routing.Countries, or "" for automatic.
	HomeCountry func(context.Context) string
	Offline     func(context.Context) bool
}

func (s *Service) provider(name string) Provider {
	for _, p := range s.Providers {
		if p.Info().Name == name {
			return p
		}
	}
	return nil
}

// Attempt says what happened at one source, for the "Not found" screen (ADD-010).
type Attempt struct {
	Source string `json:"source"`
	Label  string `json:"label"`
	Result string `json:"result"` // found, not_found, error, skipped_no_key, skipped_budget, paused, disabled, timeout
	Detail string `json:"detail,omitempty"`
	MS     int64  `json:"ms,omitempty"` // how long the source took
}

// Result of a code lookup.
type Result struct {
	Code      Code      `json:"code"`
	Valid     bool      `json:"valid"`
	Candidate *Merged   `json:"candidate,omitempty"`
	Others    []Record  `json:"others,omitempty"` // further editions found (e.g. BN returned 2 records)
	Attempts  []Attempt `json:"attempts"`
	CoverURLs []string  `json:"cover_urls,omitempty"`
	// Distributor: for a product barcode no source knows, what the
	// company's other barcodes are (ADD-190)
	Distributor *Distributor `json:"distributor,omitempty"`

	records []Record // the records merged, in priority order
}

type sourceState struct {
	enabled   sql.NullBool
	budget    sql.NullInt64
	paused    sql.NullString
	testAt    sql.NullString
	testRes   sql.NullString
	keyHint   sql.NullString
	keySealed []byte
}

func (s *Service) state(ctx context.Context, name string) sourceState {
	var st sourceState
	_ = s.DB.R.QueryRowContext(ctx, `SELECT enabled, daily_budget, paused_until, last_test_at, last_test_result FROM lookup_source_state WHERE source=?`, name).
		Scan(&st.enabled, &st.budget, &st.paused, &st.testAt, &st.testRes)
	_ = s.DB.R.QueryRowContext(ctx, `SELECT hint, secret_enc FROM lookup_credential WHERE source=?`, name).Scan(&st.keyHint, &st.keySealed)
	return st
}

func (s *Service) key(ctx context.Context, p Provider) string {
	if !p.Info().NeedsKey || s.Box == nil {
		return ""
	}
	st := s.state(ctx, p.Info().Name)
	if st.keySealed == nil {
		return ""
	}
	k, err := s.Box.Open(st.keySealed)
	if err != nil {
		return ""
	}
	return k
}

// enabled: keyless sources default on, keyed sources only with a key (LKP-090).
func (s *Service) enabled(ctx context.Context, p Provider) (bool, string) {
	st := s.state(ctx, p.Info().Name)
	if st.enabled.Valid && !st.enabled.Bool {
		return false, "disabled"
	}
	if p.Info().NeedsKey && (st.keySealed == nil || s.key(ctx, p) == "") {
		return false, "skipped_no_key"
	}
	return true, ""
}

// Budget returns the effective daily budget of a source (never above its free limit).
func (s *Service) Budget(ctx context.Context, name string) int {
	p := s.provider(name)
	if p == nil {
		return 0
	}
	st := s.state(ctx, name)
	limit := p.Info().DailyLimit
	if st.budget.Valid && st.budget.Int64 > 0 && (limit == 0 || int(st.budget.Int64) <= limit) {
		return int(st.budget.Int64)
	}
	return limit
}

func (s *Service) home(ctx context.Context) string {
	if s.HomeCountry == nil {
		return ""
	}
	return s.HomeCountry(ctx)
}

func (s *Service) offline(ctx context.Context) bool { return s.Offline != nil && s.Offline(ctx) }

// Lookup asks the chain for a code in parallel, each source with its own 5 s
// limit, and merges by chain priority (LKP-030..050). A record or film found
// is then completed (complete): by its catalogue number at the sources that
// search by one, and by the enrichers of its media family (TMDB for films).
func (s *Service) Lookup(ctx context.Context, raw string) (*Result, error) {
	c, ok := Normalize(raw)
	res := &Result{Code: c, Valid: ok, Attempts: []Attempt{}}
	if !ok {
		return res, nil // invalid code: no source is called (LKP-010)
	}
	ctx, cancel := context.WithTimeout(ctx, LookupBudget)
	defer cancel()
	// routing picks the sources for the code; the owner's order, if set,
	// decides which of them come first (merge priority)
	chain := slices.DeleteFunc(s.Ordered(ctx, s.Routing.Chain(c, s.home(ctx))), func(n string) bool {
		_, ok := s.provider(n).(CodeLookup)
		return !ok
	})
	call := s.codeCall(c)
	if _, err := s.run(ctx, res, chain, call); err != nil {
		return res, err
	}
	if res.Candidate == nil {
		// Nothing in the routed chain: ask every other source (LKP-030).
		var rest []string
		for _, p := range s.Providers {
			if _, ok := p.(CodeLookup); ok && !slices.Contains(chain, p.Info().Name) {
				rest = append(rest, p.Info().Name)
			}
		}
		rest = s.Ordered(ctx, rest)
		if ctx.Err() != nil {
			return s.done(res), nil // no time left for the other sources
		}
		if _, err := s.run(ctx, res, rest, call); err != nil {
			return res, err
		}
	}
	s.complete(ctx, res)
	if res.Candidate == nil && ctx.Err() == nil {
		res.Distributor = s.Distributor(ctx, c)
	}
	return s.done(res), nil
}

// codeCall asks a source for a code; sources without a code lookup are
// never in a code chain (run skips them).
func (s *Service) codeCall(c Code) func(context.Context, Provider, string) ([]Record, error) {
	return func(ctx context.Context, p Provider, key string) ([]Record, error) {
		return p.(CodeLookup).Lookup(ctx, s.Fetcher, c, key)
	}
}

// done fills the details of the records it returns (Record.Details).
func (s *Service) done(res *Result) *Result {
	if res.Candidate != nil {
		res.Candidate.Details = res.Candidate.ExtraDetails()
	}
	res.Others = withDetails(res.Others)
	return res
}

// complete adds to a music or film candidate what other sources know: the
// national catalogues by the catalogue number a record source gave (BN
// stores catalogue numbers, not barcodes: design 09), and the enrichers of
// its family (TMDB: director, cast, runtime, poster). Their fields only fill
// gaps. Sources already asked are not asked again.
func (s *Service) complete(ctx context.Context, res *Result) {
	m := res.Candidate
	if m == nil || ctx.Err() != nil {
		return
	}
	fam := m.Family()
	asked := map[string]bool{}
	for _, a := range res.Attempts {
		asked[a.Source] = true
	}
	var steps []string
	var calls = map[string]func(context.Context, Provider, string) ([]Record, error){}
	if catno := m.Identifiers["catalogue_no"]; catno != "" && (fam == mediatype.Music || fam == mediatype.Film) {
		for _, n := range s.Ordered(ctx, s.Routing.CatNo) {
			p := s.provider(n)
			if _, ok := p.(CatNoLookup); ok && !asked[n] && p.Info().Holds(fam) {
				steps = append(steps, n)
				calls[n] = func(ctx context.Context, p Provider, key string) ([]Record, error) {
					return p.(CatNoLookup).LookupCatNo(ctx, s.Fetcher, catno, key)
				}
			}
		}
	}
	for _, p := range s.Providers {
		n := p.Info().Name
		if _, late := p.(LateEnricher); late {
			continue // second round, below
		}
		if _, ok := p.(Enricher); ok && !asked[n] && calls[n] == nil && fam != "" && p.Info().Holds(fam) {
			steps = append(steps, n)
			cand := *m
			calls[n] = func(ctx context.Context, p Provider, key string) ([]Record, error) {
				return p.(Enricher).Enrich(ctx, s.Fetcher, cand, key)
			}
		}
	}
	if len(steps) > 0 {
		s.completeWith(ctx, res, steps, calls)
	}
	s.completeLate(ctx, res, asked)
}

// completeLate asks the late enrichers (LateEnricher) with the candidate the
// first round completed.
func (s *Service) completeLate(ctx context.Context, res *Result, asked map[string]bool) {
	m := res.Candidate
	if m == nil || ctx.Err() != nil {
		return
	}
	fam := m.Family()
	var steps []string
	calls := map[string]func(context.Context, Provider, string) ([]Record, error){}
	for _, p := range s.Providers {
		n := p.Info().Name
		if _, ok := p.(LateEnricher); ok && !asked[n] && fam != "" && p.Info().Holds(fam) {
			steps = append(steps, n)
			cand := *m
			calls[n] = func(ctx context.Context, p Provider, key string) ([]Record, error) {
				return p.(Enricher).Enrich(ctx, s.Fetcher, cand, key)
			}
		}
	}
	if len(steps) > 0 {
		s.completeWith(ctx, res, steps, calls)
	}
}

func (s *Service) completeWith(ctx context.Context, res *Result, steps []string, calls map[string]func(context.Context, Provider, string) ([]Record, error)) {
	more := &Result{Code: res.Code, Attempts: []Attempt{}}
	_, _ = s.run(ctx, more, steps, func(ctx context.Context, p Provider, key string) ([]Record, error) {
		return calls[p.Info().Name](ctx, p, key)
	})
	for i := range more.Attempts {
		more.Attempts[i].Label += " (more details)"
	}
	res.Attempts = append(res.Attempts, more.Attempts...)
	if len(more.records) == 0 {
		return
	}
	// the first answer keeps its priority; the new records fill gaps
	s.merge(res, append(slices.Clone(res.records), more.records...))
}

// EnrichFrom asks one enricher (TMDB, fanart.tv, TheAudioDB) about a
// candidate built from an item's stored data: what "Fetch missing covers"
// uses for sources without a code lookup (LKP-160). For a late enricher the
// first-round enrichers of the family are asked first for the ids it needs
// (fanart.tv needs the TMDB id of a film); their answers come from the cache
// when the item was looked up before.
func (s *Service) EnrichFrom(ctx context.Context, source string, m Merged) (*Result, error) {
	p := s.provider(source)
	if p == nil {
		return nil, platform.Invalid("unknown_source", "Unknown source.")
	}
	res := &Result{Valid: true, Attempts: []Attempt{}}
	if _, ok := p.(Enricher); !ok || !p.Info().Holds(m.Family()) {
		res.Attempts = append(res.Attempts, Attempt{Source: source, Label: p.Info().Label, Result: "not_supported"})
		return res, nil
	}
	if m.Identifiers == nil {
		m.Identifiers = map[string]string{}
	}
	enrich := func(m Merged) func(context.Context, Provider, string) ([]Record, error) {
		return func(ctx context.Context, p Provider, key string) ([]Record, error) {
			return p.(Enricher).Enrich(ctx, s.Fetcher, m, key)
		}
	}
	if _, late := p.(LateEnricher); late {
		for _, q := range s.Providers {
			if _, ok := q.(Enricher); !ok || !q.Info().Holds(m.Family()) {
				continue
			}
			if _, l := q.(LateEnricher); l {
				continue
			}
			first := &Result{Attempts: []Attempt{}}
			_, _ = s.run(ctx, first, []string{q.Info().Name}, enrich(m))
			for _, r := range first.records {
				for k, v := range r.Identifiers {
					if m.Identifiers[k] == "" {
						m.Identifiers[k] = v
					}
				}
			}
		}
	}
	if _, err := s.run(ctx, res, []string{source}, enrich(m)); err != nil {
		return res, err
	}
	res.CoverURLs = s.coverOrder(res.records, m.Family())
	return s.done(res), nil
}

// LookupFrom re-pulls a code from one chosen source (LKP-040).
func (s *Service) LookupFrom(ctx context.Context, raw, source string) (*Result, error) {
	c, ok := Normalize(raw)
	res := &Result{Code: c, Valid: ok, Attempts: []Attempt{}}
	if !ok {
		return res, nil
	}
	p := s.provider(source)
	if p == nil {
		return nil, platform.Invalid("unknown_source", "Unknown source.")
	}
	if _, ok := p.(CodeLookup); !ok {
		res.Attempts = append(res.Attempts, Attempt{Source: source, Label: p.Info().Label, Result: "not_supported"})
		return res, nil
	}
	if _, err := s.run(ctx, res, []string{source}, s.codeCall(c)); err != nil {
		return res, err
	}
	return s.done(res), nil
}

// LookupCatNo finds records and films by the catalogue number printed on
// the spine or label (ADD-140, LKP-030 "no barcode"), at the sources of the
// routing table's catalogue-number chain, then completes the candidate as a
// code lookup does.
func (s *Service) LookupCatNo(ctx context.Context, catno string, media mediatype.Family) (*Result, error) {
	catno = strings.Join(strings.Fields(catno), " ")
	if len([]rune(catno)) < 2 || len(catno) > 60 {
		return nil, platform.Invalid("catno_required", "Type the catalogue number as printed, e.g. SX 1626.")
	}
	res := &Result{Valid: true, Attempts: []Attempt{}}
	ctx, cancel := context.WithTimeout(ctx, LookupBudget)
	defer cancel()
	var chain []string
	for _, n := range s.Ordered(ctx, s.Routing.CatNo) {
		p := s.provider(n)
		if _, ok := p.(CatNoLookup); ok && (media == "" || p.Info().Holds(media)) {
			chain = append(chain, n)
		}
	}
	if _, err := s.run(ctx, res, chain, func(ctx context.Context, p Provider, key string) ([]Record, error) {
		return p.(CatNoLookup).LookupCatNo(ctx, s.Fetcher, catno, key)
	}); err != nil {
		return res, err
	}
	if res.Candidate != nil {
		if res.Candidate.Identifiers["catalogue_no"] == "" {
			res.Candidate.Identifiers["catalogue_no"] = catno
		}
		s.complete(ctx, res)
	}
	return s.done(res), nil
}

type outcome struct {
	recs []Record
	att  Attempt
}

func (s *Service) run(ctx context.Context, res *Result, chain []string, call func(context.Context, Provider, string) ([]Record, error)) (*Result, error) {
	outs := make([]outcome, len(chain))
	var wg sync.WaitGroup
	for i, name := range chain {
		p := s.provider(name)
		if p == nil {
			continue
		}
		outs[i].att = Attempt{Source: name, Label: p.Info().Label}
		if s.offline(ctx) {
			outs[i].att.Result = "offline"
			continue
		}
		if ok, why := s.enabled(ctx, p); !ok {
			outs[i].att.Result = why
			continue
		}
		key := s.key(ctx, p)
		wg.Add(1)
		go func(i int, p Provider) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, timeoutOf(p))
			defer cancel()
			t0 := time.Now()
			var recs []Record
			err := platform.Safely(func() (err error) { recs, err = call(cctx, p, key); return err })
			a := &outs[i].att
			a.MS = time.Since(t0).Milliseconds()
			defer func() { diag.Add(ctx, "source "+p.Info().Name, time.Since(t0), a.Result) }()
			switch {
			case err == nil && len(recs) > 0:
				a.Result, outs[i].recs = "found", recs
			case err == nil:
				a.Result = "not_found"
			case errors.Is(err, ErrBudget):
				a.Result = "skipped_budget"
			case errors.Is(err, ErrPaused):
				a.Result = "paused"
			case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
				a.Result = "timeout"
			default:
				a.Result, a.Detail = "error", err.Error()
			}
		}(i, p)
	}
	wg.Wait()
	var ordered []Record
	for _, o := range outs {
		if o.att.Source != "" {
			res.Attempts = append(res.Attempts, o.att)
		}
		if len(o.recs) > 0 {
			ordered = append(ordered, o.recs[0])
			res.Others = append(res.Others, o.recs[1:]...)
		}
	}
	if len(ordered) > 0 {
		res.records = append(res.records, ordered...)
		s.merge(res, res.records)
	}
	return res, nil
}

// merge sets the candidate from records in priority order, with the code's
// identifiers.
func (s *Service) merge(res *Result, ordered []Record) {
	m := Merge(ordered)
	for _, r := range ordered {
		if p := s.provider(r.Source); p != nil && len(p.Info().Leads) > 0 {
			m.lead(r, p.Info().Leads)
		}
	}
	res.Candidate = &m
	res.records = ordered
	res.CoverURLs = s.coverOrder(ordered, m.Family())
	if res.Code.ISBN13 != "" {
		m.Identifiers["isbn13"] = res.Code.ISBN13
		if res.Code.ISBN10 != "" {
			m.Identifiers["isbn10"] = res.Code.ISBN10
		}
	} else if res.Code.EAN13 != "" {
		m.Identifiers["ean"] = res.Code.EAN13
	}
	if res.Code.ISSN != "" {
		m.Identifiers["issn"] = res.Code.ISSN
	}
	if m.MediaType == "" {
		m.MediaType = map[string]string{"book": "book", "periodical": "periodical"}[res.Code.Class]
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// coverOrder lists the records' cover URLs by the sources' CoverRank for the
// candidate's media family (LKP-130, design 09). DNB/MVB covers are not used
// (libraries only).
func (s *Service) coverOrder(recs []Record, fam mediatype.Family) []string {
	var out []string
	for _, src := range CoverSources(s.Providers, fam, "") {
		for _, r := range recs {
			if r.Source == src {
				out = append(out, r.CoverURLs...)
			}
		}
	}
	return out
}
