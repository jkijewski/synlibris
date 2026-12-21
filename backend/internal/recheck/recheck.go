// Package recheck runs the owner's slow "Check catalogues again" run
// (LKP-180): items already in the library are looked up again by their code,
// one at a time at the owner's pace, through the per-source rate limits,
// daily budgets and the lookup cache. In "append" mode only empty fields are
// filled; in "overwrite" mode the catalogue's values replace the item's
// catalogue fields. The owner's own data (notes, copies with their location,
// loans and prices, reading marks, never-expose flag, media type and an own
// cover photo) is never touched, and every change goes to the item's history.
package recheck

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/importer"
	"github.com/jkijewski/synlibris/backend/internal/jobs"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// JobKind is the job queue kind of one step of a run.
const JobKind = "recheck_step"

// Modes.
const (
	Append    = "append"    // fill empty fields only
	Overwrite = "overwrite" // the catalogue's values replace the item's
)

// Pace (seconds per item).
const (
	DefaultPace = 60
	MinPace     = 10
	MaxPace     = 3600
)

// RetryAfter: an item whose sources were skipped for now (daily budget used
// up, paused after 429/503, not answering) is tried again this much later,
// at most MaxRetries times, before the run moves on.
const (
	RetryAfter = time.Hour
	MaxRetries = 3
)

// MaxSelected caps a run over selected items (the request size).
const MaxSelected = 10000

// Results of one item.
const (
	Updated    = "updated"
	Unchanged  = "unchanged"
	NotFound   = "not_found"
	NoCode     = "no_code"
	OtherItem  = "other_item"
	Postponed  = "postponed"
	Deleted    = "deleted"
	resultsMax = 500
)

// Lookup is the part of the lookup service a run uses.
type Lookup interface {
	Lookup(ctx context.Context, raw string) (*lookup.Result, error)
	LookupCatNo(ctx context.Context, catno string, media mediatype.Family) (*lookup.Result, error)
}

// Enqueuer is the job queue.
type Enqueuer interface {
	EnqueueAt(ctx context.Context, kind string, payload any, at time.Time) error
}

// Service runs re-checks.
type Service struct {
	DB      *storage.DB
	Clock   platform.Clock
	Catalog *catalog.Service
	Lookup  Lookup
	Jobs    Enqueuer
	Log     *slog.Logger
}

// Filter is the library filter as in the library list (SRCH-010).
type Filter struct {
	Q      string `json:"q,omitempty"`
	Media  string `json:"media,omitempty"`  // media type or "family:<name>"
	Status string `json:"status,omitempty"` // as the library list; "" = in the library
	// Location and Series as the library list (API 1.9, CAT-080, CAT-100)
	Location string `json:"location,omitempty"`
	Series   string `json:"series,omitempty"`
}

// Options are the owner's choices when starting a run.
type Options struct {
	Mode        string   `json:"mode"`  // append (default), overwrite
	Scope       string   `json:"scope"` // all (default), filter, selected
	Filter      Filter   `json:"filter"`
	ItemIDs     []string `json:"item_ids,omitempty"`
	PaceSeconds int      `json:"pace_seconds"`
}

// Run is the state of a run, for the progress screen.
type Run struct {
	ID          string         `json:"id"`
	State       string         `json:"state"` // running, paused, cancelled, done
	Mode        string         `json:"mode"`
	Scope       string         `json:"scope"`
	ScopeNote   string         `json:"scope_note,omitempty"`
	PaceSeconds int            `json:"pace_seconds"`
	Total       int            `json:"total"`
	Checked     int            `json:"checked"`
	Counts      map[string]int `json:"counts"`
	Waiting     bool           `json:"waiting,omitempty"` // the current item waits for a source (RetryAfter)
	EtaSeconds  int            `json:"eta_seconds,omitempty"`
	StartedAt   string         `json:"started_at"`
	UpdatedAt   string         `json:"updated_at"`
	FinishedAt  string         `json:"finished_at,omitempty"`
}

// ItemResult is one handled item of the run, for the results list.
type ItemResult struct {
	ItemID    string   `json:"item_id"`
	Title     string   `json:"title"`
	Result    string   `json:"result"`
	Fields    []string `json:"fields,omitempty"`
	Source    string   `json:"source,omitempty"`
	CheckedAt string   `json:"checked_at"`
}

// Status is the re-check screen.
type Status struct {
	Items   int          `json:"items"`             // items in the library
	Run     *Run         `json:"run,omitempty"`     // the current or last run
	Results []ItemResult `json:"results,omitempty"` // its items other than "unchanged", newest first
}

func forbidden() error { return platform.Forbidden("Only the owner re-checks the catalogue.") }

func (o *Options) normalise() error {
	if o.Mode == "" {
		o.Mode = Append
	}
	if o.Mode != Append && o.Mode != Overwrite {
		return platform.Invalid("bad_mode", "Choose “Fill empty fields” or “Overwrite”.")
	}
	if o.Scope == "" {
		o.Scope = "all"
	}
	if o.Scope != "all" && o.Scope != "filter" && o.Scope != "selected" {
		return platform.Invalid("bad_scope", "Choose the whole library, the current filter or selected items.")
	}
	if o.PaceSeconds == 0 {
		o.PaceSeconds = DefaultPace
	}
	if o.PaceSeconds < MinPace || o.PaceSeconds > MaxPace {
		return platform.Invalid("pace", "The pace must be between 10 seconds and 1 hour per item.")
	}
	if o.Scope == "selected" && len(o.ItemIDs) == 0 {
		return platform.Invalid("no_items", "Select items in the library first.")
	}
	if len(o.ItemIDs) > MaxSelected {
		return platform.Invalid("too_many", "Select at most 10,000 items, or use the whole library.")
	}
	return nil
}

// targets lists the items of a new run, in a stable order.
func (s *Service) targets(ctx context.Context, a identity.Actor, o Options) ([]string, error) {
	var ids []string
	switch o.Scope {
	case "selected":
		seen := map[string]bool{}
		for _, id := range o.ItemIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			live, err := s.Catalog.IsLive(ctx, id)
			if err != nil {
				return nil, err
			}
			if live {
				ids = append(ids, id)
			}
		}
	case "filter":
		cursor := ""
		for {
			page, err := s.Catalog.List(ctx, a, catalog.ListQuery{Q: o.Filter.Q, Media: o.Filter.Media, Status: o.Filter.Status, Location: o.Filter.Location, Series: o.Filter.Series, Cursor: cursor, Limit: 200})
			if err != nil {
				return nil, err
			}
			for _, it := range page.Items {
				ids = append(ids, it.ID)
			}
			if page.NextCursor == "" || page.NextCursor == cursor {
				break
			}
			cursor = page.NextCursor
		}
	default:
		return s.Catalog.LiveIDs(ctx)
	}
	return ids, nil
}

func scopeNote(o Options) string {
	if o.Scope != "filter" {
		return ""
	}
	var parts []string
	if o.Filter.Q != "" {
		parts = append(parts, "“"+o.Filter.Q+"”")
	}
	if o.Filter.Media != "" {
		parts = append(parts, strings.TrimPrefix(o.Filter.Media, "family:"))
	}
	if o.Filter.Status != "" {
		parts = append(parts, strings.ReplaceAll(o.Filter.Status, "_", " "))
	}
	return strings.Join(parts, ", ")
}

// Start begins a run; only one runs at a time. The items are fixed now.
func (s *Service) Start(ctx context.Context, a identity.Actor, o Options) (*Run, error) {
	if !a.IsOwner() {
		return nil, forbidden()
	}
	if err := o.normalise(); err != nil {
		return nil, err
	}
	ids, err := s.targets(ctx, a, o)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, platform.Invalid("no_items", "No items to check.")
	}
	id, err := s.runs().Begin(ctx, func(tx *sql.Tx, id string, now time.Time) error {
		ts := storage.Now(now)
		// keep the results of the last run only
		if _, err := tx.ExecContext(ctx, `DELETE FROM recheck_item`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recheck_run WHERE state IN ('cancelled','done')`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recheck_run (id, state, mode, scope, scope_note, pace_seconds, total, started_by, started_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?)`, id, jobs.Running, o.Mode, o.Scope, scopeNote(o), o.PaceSeconds, len(ids), a.UserID, ts, ts); err != nil {
			return err
		}
		st, err := tx.PrepareContext(ctx, `INSERT INTO recheck_item (run_id, pos, item_id) VALUES (?,?,?)`)
		if err != nil {
			return err
		}
		defer st.Close()
		for i, it := range ids {
			if _, err := st.ExecContext(ctx, id, i, it); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.get(ctx, id)
}

// Status returns the number of items, the latest run and its results.
func (s *Service) Status(ctx context.Context, a identity.Actor) (*Status, error) {
	if !a.IsOwner() {
		return nil, forbidden()
	}
	st := &Status{Results: []ItemResult{}}
	var err error
	if st.Items, err = s.Catalog.CountLive(ctx); err != nil {
		return nil, err
	}
	id, _, err := s.runs().Latest(ctx)
	if err != nil || id == "" {
		return st, err
	}
	if st.Run, err = s.get(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.R.QueryContext(ctx, `SELECT item_id, result, COALESCE(fields,''), COALESCE(source,''), checked_at
		FROM recheck_item WHERE run_id=? AND result IS NOT NULL AND result<>'unchanged' ORDER BY checked_at DESC, pos DESC LIMIT ?`, id, resultsMax)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var r ItemResult
		var fields string
		if err := rows.Scan(&r.ItemID, &r.Result, &fields, &r.Source, &r.CheckedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(fields), &r.Fields)
		st.Results = append(st.Results, r)
		ids = append(ids, r.ItemID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	briefs, err := s.Catalog.Briefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range st.Results {
		st.Results[i].Title = briefs[st.Results[i].ItemID].Title
	}
	return st, nil
}

func (s *Service) get(ctx context.Context, id string) (*Run, error) {
	var r Run
	var counts string
	var fin sql.NullString
	var retries, position int
	err := s.DB.R.QueryRowContext(ctx, `SELECT id, state, mode, scope, scope_note, pace_seconds, total, position, retries, counts, started_at, updated_at, finished_at
		FROM recheck_run WHERE id=?`, id).Scan(&r.ID, &r.State, &r.Mode, &r.Scope, &r.ScopeNote, &r.PaceSeconds, &r.Total, &position, &retries, &counts,
		&r.StartedAt, &r.UpdatedAt, &fin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, platform.NotFound("No such re-check.")
	}
	if err != nil {
		return nil, err
	}
	r.Checked, r.FinishedAt = position, fin.String
	_ = json.Unmarshal([]byte(counts), &r.Counts)
	if r.Counts == nil {
		r.Counts = map[string]int{}
	}
	if r.State == "running" || r.State == "paused" {
		r.Waiting = retries > 0
		if left := r.Total - r.Checked; left > 0 {
			r.EtaSeconds = left * r.PaceSeconds
		}
	}
	return &r, nil
}

// Control pauses, resumes or cancels the current run.
func (s *Service) Control(ctx context.Context, a identity.Actor, act string) (*Run, error) {
	if !a.IsOwner() {
		return nil, forbidden()
	}
	id, err := s.runs().Control(ctx, act)
	if err != nil {
		return nil, err
	}
	return s.get(ctx, id)
}

// Step is the job handler: one item, then the next step after the pace.
func (s *Service) Step(ctx context.Context, payload json.RawMessage) error {
	runs := s.runs()
	p, ok, err := runs.Current(ctx, payload)
	if err != nil || !ok {
		return err
	}
	var mode, startedBy string
	var pace, position, retries int
	if err := s.DB.R.QueryRowContext(ctx, `SELECT mode, started_by, pace_seconds, position, retries FROM recheck_run WHERE id=?`, p.RunID).
		Scan(&mode, &startedBy, &pace, &position, &retries); err != nil {
		return err
	}
	now := s.Clock.Now()
	var itemID string
	err = s.DB.R.QueryRowContext(ctx, `SELECT item_id FROM recheck_item WHERE run_id=? AND pos=?`, p.RunID, position).Scan(&itemID)
	if errors.Is(err, sql.ErrNoRows) {
		err = runs.Finish(ctx, p.RunID)
		if s.Log != nil {
			s.Log.Info("catalogue re-check done", "run", p.RunID)
		}
		return err
	}
	if err != nil {
		return err
	}
	a := identity.Actor{UserID: startedBy, Role: identity.RoleOwner, Name: "Catalogue re-check"}
	out, err := s.item(ctx, a, itemID, mode, retries >= MaxRetries)
	if err != nil {
		if ctx.Err() != nil {
			return err // shutting down: the step is retried
		}
		if errors.Is(err, platform.ErrPrecondition) {
			return err // edited meanwhile: the queue tries the step again shortly
		}
		if s.Log != nil {
			s.Log.Warn("re-check of an item failed", "item", itemID, "err", err.Error())
		}
		out = outcome{Result: Postponed}
	}
	if out.Result == Postponed && retries < MaxRetries {
		// a source is skipped for now: the same item again later
		if _, err := s.DB.W.ExecContext(ctx, `UPDATE recheck_run SET retries=retries+1, updated_at=? WHERE id=?`, storage.Now(now), p.RunID); err != nil {
			return err
		}
		return runs.Next(ctx, p, RetryAfter)
	}
	var fields any
	if len(out.Fields) > 0 {
		b, _ := json.Marshal(out.Fields)
		fields = string(b)
	}
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ts := storage.Now(s.Clock.Now())
	if _, err := tx.ExecContext(ctx, `UPDATE recheck_item SET result=?, fields=?, source=?, checked_at=? WHERE run_id=? AND pos=?`,
		out.Result, fields, nz(out.Source), ts, p.RunID, position); err != nil {
		return err
	}
	var counts string
	if err := tx.QueryRowContext(ctx, `SELECT counts FROM recheck_run WHERE id=?`, p.RunID).Scan(&counts); err != nil {
		return err
	}
	c := map[string]int{}
	_ = json.Unmarshal([]byte(counts), &c)
	c[out.Result]++
	cb, _ := json.Marshal(c)
	if _, err := tx.ExecContext(ctx, `UPDATE recheck_run SET position=position+1, retries=0, counts=?, updated_at=? WHERE id=?`, string(cb), ts, p.RunID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return runs.Next(ctx, p, time.Duration(pace)*time.Second)
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type outcome struct {
	Result string
	Fields []string
	Source string
}

// transient: the source did not answer now but may later.
func transient(r string) bool {
	switch r {
	case "skipped_budget", "paused", "error", "timeout", "offline":
		return true
	}
	return false
}

// item re-checks one item. lastTry: sources skipped for now no longer
// postpone it; what was found is used.
func (s *Service) item(ctx context.Context, a identity.Actor, itemID, mode string, lastTry bool) (outcome, error) {
	it, err := s.Catalog.Get(ctx, a, itemID)
	if err != nil {
		if errors.Is(err, platform.ErrNotFound) {
			return outcome{Result: Deleted}, nil
		}
		return outcome{}, err
	}
	if it.DeletedAt != "" {
		return outcome{Result: Deleted}, nil
	}
	res, err := s.find(ctx, it)
	if err != nil {
		return outcome{}, err
	}
	if res == nil {
		return outcome{Result: NoCode}, nil
	}
	if res.Candidate == nil {
		for _, at := range res.Attempts {
			if transient(at.Result) && !lastTry {
				return outcome{Result: Postponed}, nil
			}
		}
		return outcome{Result: NotFound}, nil
	}
	if mode == Overwrite && !lastTry {
		// a source ahead of the one that answered was skipped: its data
		// would win the merge, so wait for it rather than overwrite with less
		for _, at := range res.Attempts {
			if at.Result == "found" {
				break
			}
			if transient(at.Result) {
				return outcome{Result: Postponed}, nil
			}
		}
	}
	c := res.Candidate
	src := c.Source
	if src == "" {
		src = c.FieldSources["title"]
	}
	if importer.OtherBook(it, c.Record) {
		return outcome{Result: OtherItem, Source: src}, nil // the code is another work's: nothing changes
	}
	patch, changed := Build(it, c, mode == Overwrite)
	if len(changed) > 0 {
		if _, err := s.Catalog.Update(ctx, a, it.ID, it.Version, patch); err != nil {
			return outcome{}, err
		}
		fs := map[string]string{}
		for _, f := range changed {
			if p := c.FieldSources[sourceField(f)]; p != "" {
				fs[f] = p
			} else if f != "details" && f != "identifiers" {
				fs[f] = src
			}
		}
		if err := s.Catalog.SetFieldSources(ctx, it.ID, fs); err != nil {
			return outcome{}, err
		}
	}
	if !it.HasCover && len(res.CoverURLs) > 0 {
		// a missing cover is fetched as for a new item; an existing one,
		// above all an own photo, is never replaced
		urls := res.CoverURLs
		if len(urls) > 10 {
			urls = urls[:10]
		}
		if err := s.Jobs.EnqueueAt(ctx, "fetch_cover", map[string]any{"item_id": it.ID, "urls": urls}, s.Clock.Now()); err != nil {
			return outcome{}, err
		}
	}
	if len(changed) == 0 {
		return outcome{Result: Unchanged, Source: src}, nil
	}
	return outcome{Result: Updated, Fields: changed, Source: src}, nil
}

// find looks the item up by its code: ISBN, ISSN or barcode first, else the
// catalogue number of a record or film. nil: the item has no code (items
// entered by hand without one are left to the monthly re-check, LKP-120).
func (s *Service) find(ctx context.Context, it *catalog.Item) (*lookup.Result, error) {
	for _, kind := range []string{"isbn13", "ean", "upc", "issn", "isbn10"} {
		for _, id := range it.Identifiers {
			if id.Kind != kind || strings.TrimSpace(id.Value) == "" {
				continue
			}
			if _, ok := lookup.Normalize(id.Value); !ok {
				continue
			}
			return s.Lookup.Lookup(ctx, id.Value)
		}
	}
	fam := mediatype.FamilyOf(it.MediaType)
	if fam == mediatype.Music || fam == mediatype.Film {
		for _, id := range it.Identifiers {
			if id.Kind == "catalogue_no" && strings.TrimSpace(id.Value) != "" {
				return s.Lookup.LookupCatNo(ctx, id.Value, fam)
			}
		}
	}
	return nil, nil
}

// sourceField maps an item field to the lookup's field-source name.
func sourceField(f string) string {
	switch f {
	case "contributors":
		return "people"
	case "series_name", "series_number":
		return "series"
	case "format_detail":
		return "format"
	}
	return f
}

// Build makes the patch for an item from a catalogue record: in append mode
// only empty fields get the catalogue's value; in overwrite mode every field
// the catalogue has a value for takes it. A field the catalogue has no value
// for is never emptied. Media type, notes and the never-expose flag are not
// catalogue fields and stay; identifiers are only added. It returns the
// names of the changed fields ("details" for the Details page).
func Build(it *catalog.Item, c *lookup.Merged, overwrite bool) (catalog.ItemPatch, []string) {
	var p catalog.ItemPatch
	var changed []string
	str := func(name, cur, nw string, set func(string)) {
		nw = strings.TrimSpace(nw)
		if nw == "" || nw == strings.TrimSpace(cur) {
			return
		}
		if overwrite || strings.TrimSpace(cur) == "" {
			set(nw)
			changed = append(changed, name)
		}
	}
	num := func(name string, cur, nw int, set func(int)) {
		if nw <= 0 || nw == cur {
			return
		}
		if overwrite || cur == 0 {
			set(nw)
			changed = append(changed, name)
		}
	}
	str("title", it.Title, c.Title, func(v string) { p.Title = &v })
	str("subtitle", it.Subtitle, c.Subtitle, func(v string) { p.Subtitle = &v })
	str("original_title", it.OriginalTitle, c.OriginalTitle, func(v string) { p.OriginalTitle = &v })
	str("publisher", it.Publisher, c.Publisher, func(v string) { p.Publisher = &v })
	num("published_year", it.PublishedYear, c.Year, func(v int) { p.PublishedYear = &v })
	str("language", it.Language, c.Language, func(v string) { p.Language = &v })
	str("edition", it.Edition, c.Edition, func(v string) { p.Edition = &v })
	str("format_detail", it.FormatDetail, c.Format, func(v string) { p.FormatDetail = &v })
	num("pages", it.Pages, c.Pages, func(v int) { p.Pages = &v })
	num("runtime", it.Runtime, c.Runtime, func(v int) { p.Runtime = &v })
	str("description", it.Description, c.Description, func(v string) { p.Description = &v })
	str("series_name", it.SeriesName, c.Series, func(v string) { p.SeriesName = &v })
	str("series_number", it.SeriesNumber, c.SeriesNumber, func(v string) { p.SeriesNumber = &v })

	if len(c.People) > 0 && (overwrite || len(it.Contributors) == 0) {
		var cs []catalog.Contributor
		for _, x := range c.People {
			if strings.TrimSpace(x.Name) == "" {
				continue
			}
			role := x.Role
			if role == "" {
				role = "author"
			}
			cs = append(cs, catalog.Contributor{Name: strings.TrimSpace(x.Name), Role: role})
		}
		if len(cs) > 0 && !reflect.DeepEqual(cs, it.Contributors) {
			p.Contributors = &cs
			changed = append(changed, "contributors")
		}
	}

	// identifiers: kinds the item does not have yet are added, none removed
	have := map[string]bool{}
	for _, id := range it.Identifiers {
		have[id.Kind] = true
	}
	ids := append([]catalog.Identifier(nil), it.Identifiers...)
	for _, kind := range sortedKeys(c.Identifiers) {
		v := strings.TrimSpace(c.Identifiers[kind])
		if v == "" || have[kind] {
			continue
		}
		ids = append(ids, catalog.Identifier{Kind: kind, Value: v})
	}
	if len(ids) > len(it.Identifiers) {
		p.Identifiers = &ids
		changed = append(changed, "identifiers")
	}

	// Details page (item.extra): catalogue keys only; other keys (import
	// notes, the owner's own) stay as they are
	ex := map[string]any{}
	_ = json.Unmarshal(it.Extra, &ex)
	exChanged := false
	for k, v := range c.ExtraDetails() {
		cur, has := ex[k]
		if k == "links" {
			// record links add up: every catalogue's page is worth keeping
			links, _ := cur.(map[string]any)
			if links == nil {
				links = map[string]any{}
			}
			added := false
			for src, u := range c.Links {
				if old, ok := links[src]; !ok || (overwrite && old != u) {
					links[src] = u
					added = true
				}
			}
			if added {
				ex[k], exChanged = links, true
			}
			continue
		}
		if has && !emptyValue(cur) && !overwrite {
			continue
		}
		if has && sameJSON(cur, v) {
			continue
		}
		ex[k], exChanged = v, true
	}
	if exChanged {
		b, _ := json.Marshal(ex)
		raw := json.RawMessage(b)
		p.Extra = &raw
		changed = append(changed, "details")
	}
	return p, changed
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func sameJSON(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// runs is the run life cycle (jobs.Runs) over recheck_run.
func (s *Service) runs() *jobs.Runs {
	return &jobs.Runs{DB: s.DB, Clock: s.Clock, Jobs: s.Jobs, Log: s.Log, Table: "recheck_run", Kind: JobKind,
		Busy: "A re-check is already going. Cancel it first.", None: "No re-check is going."}
}

// ClearTx deletes every re-check run ("Clear all data", EXP-130).
func (s *Service) ClearTx(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recheck_item`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM recheck_run`)
	return err
}
