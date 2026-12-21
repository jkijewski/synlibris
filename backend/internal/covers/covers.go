// Package covers runs the owner's slow "Fetch missing covers" job (design 09,
// LKP-160): one item at a time, at the owner's pace, through the per-source
// rate limits and daily budgets, never replacing an existing cover.
package covers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"log/slog"
	"maps"
	"strconv"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/jobs"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/media"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// JobKind is the job queue kind of one step of a run.
const JobKind = "cover_fetch_step"

// OLCovers is the limiter key for Open Library cover images: 100 requests
// per 5 minutes per IP, so at most one every 4 s.
const OLCovers = "openlibrary_covers"

// RecheckAfter: items and sources tried without success are skipped this long.
const RecheckAfter = 30 * 24 * time.Hour

// Defaults and limits of the pace (seconds per item).
const (
	DefaultPace = 60
	MinPace     = 10
	MaxPace     = 3600
)

// Lookup is the part of the lookup service the run uses.
type Lookup interface {
	LookupFrom(ctx context.Context, raw, source string) (*lookup.Result, error)
	// EnrichFrom asks a source that completes a candidate (TMDB, fanart.tv,
	// TheAudioDB) about the item's stored data.
	EnrichFrom(ctx context.Context, source string, m lookup.Merged) (*lookup.Result, error)
}

// Downloader fetches an image within the source limits.
type Downloader interface {
	Download(ctx context.Context, source, rawURL string) (int, []byte, error)
	// DownloadCached also says how long the image may be kept (cache headers).
	DownloadCached(ctx context.Context, source, rawURL string) (int, []byte, time.Duration, error)
}

// CacheOnly lists the sources whose images may only be kept as a cache,
// with the longest their terms allow (0: as the cache headers say). Google
// APIs Terms: no copies beyond what the cache headers allow; Discogs API
// Terms: images not older than 6 hours (LKP-130, design 09).
var CacheOnly = map[string]time.Duration{
	"googlebooks": 0,
	"discogs":     6 * time.Hour,
}

// RetryAfter: a cached cover whose source did not answer at refresh time is
// deleted and asked for again this much later.
const RetryAfter = time.Hour

// MinKeep: a cached image whose headers allow less than this is not stored
// at all (no-store, no-cache, max-age=0).
const MinKeep = time.Minute

// Enqueuer is the job queue.
type Enqueuer interface {
	EnqueueAt(ctx context.Context, kind string, payload any, at time.Time) error
}

// Service runs missing-cover fetches.
type Service struct {
	DB      *storage.DB
	Clock   platform.Clock
	Catalog *catalog.Service
	Lookup  Lookup
	Fetch   Downloader
	Media   *media.Store
	Jobs    Enqueuer
	Log     *slog.Logger
}

// Options are the owner's choices when starting a run.
type Options struct {
	MediaType      string `json:"media_type,omitempty"`
	AddedAfter     string `json:"added_after,omitempty"`  // YYYY-MM-DD
	AddedBefore    string `json:"added_before,omitempty"` // YYYY-MM-DD
	IncludeChecked bool   `json:"include_checked"`
	PaceSeconds    int    `json:"pace_seconds"`
}

// Run is the state of a run, for the progress screen.
type Run struct {
	ID           string            `json:"id"`
	State        string            `json:"state"` // running, paused, cancelled, done
	Options      Options           `json:"options"`
	Total        int               `json:"total"`
	Checked      int               `json:"checked"`
	Found        int               `json:"found"`
	FoundBy      map[string]int    `json:"found_by"`
	Skipped      map[string]string `json:"skipped,omitempty"` // source -> why it is skipped now
	StillMissing int               `json:"still_missing"`
	EtaSeconds   int               `json:"eta_seconds,omitempty"`
	StartedAt    string            `json:"started_at"`
	UpdatedAt    string            `json:"updated_at"`
	FinishedAt   string            `json:"finished_at,omitempty"`
}

// Status is the cover overview for the web UI.
type Status struct {
	Missing int  `json:"missing"`       // items without a cover
	Run     *Run `json:"run,omitempty"` // the current or last run
}

func (o *Options) normalise() error {
	if o.PaceSeconds == 0 {
		o.PaceSeconds = DefaultPace
	}
	if o.PaceSeconds < MinPace || o.PaceSeconds > MaxPace {
		return platform.Invalid("pace", "The pace must be between 10 seconds and 1 hour per item.")
	}
	for _, d := range []string{o.AddedAfter, o.AddedBefore} {
		if d == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return platform.Invalid("date", "Dates must look like 2026-12-31.")
		}
	}
	return nil
}

// filter chooses the items without a cover that this run should look at.
func (o Options) filter(now time.Time) catalog.NoCoverFilter {
	f := catalog.NoCoverFilter{MediaType: o.MediaType, AddedAfter: o.AddedAfter, AddedBefore: o.AddedBefore}
	if !o.IncludeChecked {
		f.CheckedBefore = now.Add(-RecheckAfter)
	}
	return f
}

// Start begins a run; only one runs at a time.
func (s *Service) Start(ctx context.Context, a identity.Actor, o Options) (*Run, error) {
	if !a.IsOwner() {
		return nil, platform.Forbidden("Only the owner runs cover fetches.")
	}
	if err := o.normalise(); err != nil {
		return nil, err
	}
	now := s.Clock.Now()
	if err := s.Measure(ctx, 0); err != nil {
		return nil, err
	}
	total, err := s.Catalog.CountNoCover(ctx, o.filter(now))
	if err != nil {
		return nil, err
	}
	id, err := s.runs().Begin(ctx, func(tx *sql.Tx, id string, now time.Time) error {
		ts := storage.Now(now)
		_, err := tx.ExecContext(ctx, `INSERT INTO cover_fetch_run (id, state, media_type, added_after, added_before, include_checked, pace_seconds, total,
			started_by, started_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`, id, jobs.Running, nz(o.MediaType), nz(o.AddedAfter), nz(o.AddedBefore),
			o.IncludeChecked, o.PaceSeconds, total, a.UserID, ts, ts)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.get(ctx, id)
}

// Measure records the size of stored covers not measured yet, so small
// ones are found (at most limit; 0 = all). It reads only the files' headers.
func (s *Service) Measure(ctx context.Context, limit int) error {
	for {
		n := 500
		if limit > 0 {
			n = min(n, limit)
		}
		todo, err := s.Catalog.UnmeasuredCovers(ctx, n)
		if err != nil || len(todo) == 0 {
			return err
		}
		for id, p := range todo {
			if err := s.Catalog.SetCoverPx(ctx, id, p, s.Media.LongSide(p)); err != nil {
				return err
			}
		}
		if limit > 0 {
			if limit -= len(todo); limit <= 0 {
				return nil
			}
		}
		if len(todo) < n {
			return nil
		}
	}
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Status returns the number of items without a cover and the latest run.
func (s *Service) Status(ctx context.Context, a identity.Actor) (*Status, error) {
	if !a.IsOwner() {
		return nil, platform.Forbidden("Only the owner runs cover fetches.")
	}
	st := &Status{}
	missing, err := s.Catalog.CountNoCover(ctx, catalog.NoCoverFilter{})
	if err != nil {
		return nil, err
	}
	st.Missing = missing
	id, _, err := s.runs().Latest(ctx)
	if err != nil || id == "" {
		return st, err
	}
	if st.Run, err = s.get(ctx, id); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *Service) get(ctx context.Context, id string) (*Run, error) {
	var r Run
	var mt, after, before, fin sql.NullString
	var foundBy, skipped string
	err := s.DB.R.QueryRowContext(ctx, `SELECT id, state, media_type, added_after, added_before, include_checked, pace_seconds, total, checked, found,
		found_by, skipped, started_at, updated_at, finished_at FROM cover_fetch_run WHERE id=?`, id).
		Scan(&r.ID, &r.State, &mt, &after, &before, &r.Options.IncludeChecked, &r.Options.PaceSeconds, &r.Total, &r.Checked, &r.Found,
			&foundBy, &skipped, &r.StartedAt, &r.UpdatedAt, &fin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, platform.NotFound("No such cover run.")
	}
	if err != nil {
		return nil, err
	}
	r.Options.MediaType, r.Options.AddedAfter, r.Options.AddedBefore, r.FinishedAt = mt.String, after.String, before.String, fin.String
	_ = json.Unmarshal([]byte(foundBy), &r.FoundBy)
	_ = json.Unmarshal([]byte(skipped), &r.Skipped)
	if r.FoundBy == nil {
		r.FoundBy = map[string]int{}
	}
	if r.State == "running" || r.State == "paused" {
		left := r.Total - r.Checked
		if left > 0 {
			r.EtaSeconds = left * r.Options.PaceSeconds
		}
	}
	r.StillMissing = r.Checked - r.Found
	return &r, nil
}

// Control pauses, resumes or cancels the current run.
func (s *Service) Control(ctx context.Context, a identity.Actor, act string) (*Run, error) {
	if !a.IsOwner() {
		return nil, platform.Forbidden("Only the owner runs cover fetches.")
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
	r, err := s.get(ctx, p.RunID)
	if err != nil {
		return err
	}
	var cursor string
	if err := s.DB.R.QueryRowContext(ctx, `SELECT cursor FROM cover_fetch_run WHERE id=?`, r.ID).Scan(&cursor); err != nil {
		return err
	}
	now := s.Clock.Now()
	if err := s.Measure(ctx, 200); err != nil {
		return err
	}
	itemID, more, err := s.Catalog.NextNoCover(ctx, r.Options.filter(now), cursor)
	if err == nil && !more {
		err = runs.Finish(ctx, r.ID)
		if s.Log != nil {
			s.Log.Info("cover run done", "checked", r.Checked, "found", r.Found)
		}
		return err
	}
	if err != nil {
		return err
	}
	source, skipped, err := s.item(ctx, itemID, now)
	if err != nil && ctx.Err() != nil {
		return err // shutting down: the step is retried
	}
	if r.FoundBy == nil {
		r.FoundBy = map[string]int{}
	}
	found := 0
	if source != "" {
		found = 1
		r.FoundBy[source]++
	}
	fb, _ := json.Marshal(r.FoundBy)
	if r.Skipped == nil {
		r.Skipped = map[string]string{}
	}
	// the latest reason per source, shown on the progress screen; a source
	// that answers normally again loses its note, errors are counted
	for src, why := range skipped {
		switch why {
		case "":
			delete(r.Skipped, src)
		case "error":
			r.Skipped[src] = countErrors(r.Skipped[src])
		default:
			r.Skipped[src] = why
		}
	}
	if source != "" {
		delete(r.Skipped, source)
	}
	sk, _ := json.Marshal(r.Skipped)
	if _, err := s.DB.W.ExecContext(ctx, `UPDATE cover_fetch_run SET checked=checked+1, found=found+?, found_by=?, skipped=?, cursor=?, updated_at=? WHERE id=?`,
		found, string(fb), string(sk), itemID, storage.Now(s.Clock.Now()), r.ID); err != nil {
		return err
	}
	return runs.Next(ctx, p, time.Duration(r.Options.PaceSeconds)*time.Second)
}

// chain: the cover sources for a media family, in priority order (design
// 09, Info.CoverRank): for books e-ISBN (Polish ISBNs only), Google Books
// (with the owner's key), Open Library, Hardcover (with the owner's token);
// for records Discogs (with the owner's token), the Cover Art Archive through
// MusicBrainz, TheAudioDB and fanart.tv (with the owner's keys); for films
// TMDB and fanart.tv posters, found by the item's title or stored TMDB id.
func chain(fam mediatype.Family, isbn string) []string {
	return lookup.CoverSources(lookup.All(), fam, isbn)
}

// item tries the cover chain for one item. It returns the source that gave a
// cover ("" if none) and the sources skipped for now (budget, pause, no key).
func (s *Service) item(ctx context.Context, itemID string, now time.Time) (string, map[string]string, error) {
	skipped := map[string]string{}
	cs, err := s.Catalog.CoverStateOf(ctx, itemID)
	if err != nil || (cs.CoverPath != "" && (cs.CoverPx == 0 || cs.CoverPx >= catalog.SmallCover || cs.CoverSource == "own_photo")) {
		return "", skipped, err // gone, or has a good cover: never replace it
	}
	// a small cover (a source's preview) is replaced only by a bigger one
	minPx := 0
	if cs.CoverPath != "" {
		minPx = cs.CoverPx
	}
	tried := map[string]string{}
	_ = json.Unmarshal([]byte(cs.SourcesTried), &tried)
	fam := mediatype.FamilyOf(cs.MediaType)
	code, isbn := s.code(ctx, itemID, fam)
	cand := candidate(cs, code)
	if code == "" && !(fam == mediatype.Film && cs.Title != "") && cs.Identifiers["musicbrainz_id"] == "" {
		// items without a code wait for a photo; films can still be found
		// by title, records by their MusicBrainz id
		return "", skipped, s.markChecked(ctx, itemID, tried, now)
	}
	postponed := false
	for _, src := range chain(fam, isbn) {
		if t, ok := tried[src]; ok && t > storage.Now(now.Add(-RecheckAfter)) {
			continue
		}
		urls, link, why := s.urls(ctx, src, code, cand)
		if why != "" {
			skipped[src] = why
			if why != "no key" && why != "disabled" {
				postponed = true // try this source again in a later run
			}
			continue
		}
		if link == "" {
			link = recordURL(src, isbn)
		}
		for _, u := range urls {
			ok, why, err := s.take(ctx, itemID, src, u, link, minPx, cs.CoverPath)
			if err != nil {
				return "", skipped, err
			}
			if ok {
				return src, skipped, nil
			}
			if !final(why) {
				skipped[src] = why
				postponed = true
			} else if why == DrawnPDF && s.Log != nil {
				s.Log.Info("cover is a drawn PDF, waits for a photo", "source", src, "item", itemID)
			}
		}
		if _, ok := skipped[src]; !ok {
			tried[src] = storage.Now(now)
			skipped[src] = "" // answered normally: clears an earlier note of this run
		}
	}
	if postponed {
		return "", skipped, s.saveTried(ctx, itemID, tried)
	}
	return "", skipped, s.markChecked(ctx, itemID, tried, now)
}

// code returns the code a cover is looked up by: the ISBN for books (and
// box sets and other items that have one), the barcode (EAN or UPC) for
// records and films; isbn is set only for an ISBN.
func (s *Service) code(ctx context.Context, itemID string, fam mediatype.Family) (code, isbn string) {
	if fam == mediatype.Music || fam == mediatype.Film {
		v, _ := s.Catalog.FirstIdentifier(ctx, itemID, "ean", "upc")
		if c, ok := lookup.Normalize(v); ok && c.ISBN13 == "" {
			return c.Primary(), ""
		}
		return "", ""
	}
	isbn = s.isbn(ctx, itemID)
	return isbn, isbn
}

func (s *Service) isbn(ctx context.Context, itemID string) string {
	v, _ := s.Catalog.FirstIdentifier(ctx, itemID, "isbn13", "isbn10")
	if v == "" {
		return ""
	}
	c, ok := lookup.Normalize(v)
	if !ok || c.ISBN13 == "" {
		return ""
	}
	return c.ISBN13
}

// candidate is the item as a source that completes candidates sees it.
func candidate(cs catalog.CoverState, code string) lookup.Merged {
	ids := maps.Clone(cs.Identifiers)
	if ids == nil {
		ids = map[string]string{}
	}
	if c, ok := lookup.Normalize(code); ok && c.ISBN13 == "" && ids["ean"] == "" && c.EAN13 != "" {
		ids["ean"] = c.EAN13
	}
	return lookup.Merged{Record: lookup.Record{MediaType: cs.MediaType, Title: cs.Title, OriginalTitle: cs.OriginalTitle, Year: cs.Year,
		Language: cs.Language, Identifiers: ids}}
}

// urls returns the cover URLs a source has for a code (or, for a source that
// completes candidates, for the item's stored data) and the page of its
// record, or why it is skipped.
func (s *Service) urls(ctx context.Context, src, code string, cand lookup.Merged) ([]string, string, string) {
	if src == "openlibrary" {
		if code == "" {
			return nil, "", "not found"
		}
		return []string{"https://covers.openlibrary.org/b/isbn/" + code + "-L.jpg?default=false"}, "", ""
	}
	var res *lookup.Result
	var err error
	if codeLookup(src) {
		if code == "" {
			return nil, "", "not found"
		}
		res, err = s.Lookup.LookupFrom(ctx, code, src)
	} else {
		res, err = s.Lookup.EnrichFrom(ctx, src, cand)
	}
	if err != nil {
		return nil, "", "error"
	}
	for _, a := range res.Attempts {
		switch a.Result {
		case "skipped_no_key":
			return nil, "", "no key"
		case "disabled":
			return nil, "", "disabled"
		case "skipped_budget":
			return nil, "", "daily budget used"
		case "paused":
			return nil, "", "paused by the source"
		case "error", "timeout":
			return nil, "", "error"
		case "not_supported":
			return nil, "", "not found"
		}
	}
	link := ""
	if res.Candidate != nil {
		link = res.Candidate.Links[src]
	}
	return res.CoverURLs, link, ""
}

// download fetches one image within the limits; "" means it worked. For a
// cache-only source it also says how long the image may be kept.
// Download fetches one cover image within the source's limits (for wishlist
// covers); why is non-empty when it can't be used.
func (s *Service) Download(ctx context.Context, src, u string) ([]byte, string) {
	b, _, why := s.download(ctx, src, u)
	return b, why
}

func (s *Service) download(ctx context.Context, src, u string) ([]byte, time.Duration, string) {
	key := "covers_" + src
	if src == "openlibrary" {
		key = OLCovers
	}
	var status int
	var b []byte
	var keep time.Duration
	var err error
	limit, cached := CacheOnly[src]
	if cached {
		status, b, keep, err = s.Fetch.DownloadCached(ctx, key, u)
		if limit > 0 && keep > limit {
			keep = limit
		}
	} else {
		status, b, err = s.Fetch.Download(ctx, key, u)
	}
	b, why := s.checkImage(status, b, err)
	if why == "" && cached && keep < MinKeep {
		return nil, 0, "not cacheable"
	}
	return b, keep, why
}

// DrawnPDF: the source's cover is a PDF drawn with text and shapes, with no
// picture in it (some e-ISBN covers); SynLibris cannot render it, so the
// item waits for a photo, as when the source has no cover.
const DrawnPDF = "drawn PDF, no picture"

// final reports whether a reason means the source has no usable cover for
// the item (as opposed to "ask again later").
func final(why string) bool {
	return why == "not found" || why == "not an image" || why == "not cacheable" || why == DrawnPDF || why == NotBigger
}

// countErrors turns a source's note into "N error(s), retried later",
// counting on from an earlier note of the same run.
func countErrors(prev string) string {
	n := 0
	if _, err := fmt.Sscanf(prev, "%d error", &n); err != nil {
		n = 0
	}
	n++
	if n == 1 {
		return "1 error, retried later"
	}
	return strconv.Itoa(n) + " errors, retried later"
}

// gone: the source says the image is no longer there.
func gone(status int) bool { return status == 404 || status == 410 }

func (s *Service) checkImage(status int, b []byte, err error) ([]byte, string) {
	switch {
	case errors.Is(err, lookup.ErrBudget):
		return nil, "daily budget used"
	case errors.Is(err, lookup.ErrPaused):
		return nil, "paused by the source"
	case err != nil:
		return nil, "error"
	case gone(status):
		return nil, "not found"
	case status != 200:
		return nil, "error"
	}
	if bytes.HasPrefix(b, []byte("%PDF")) {
		if b, err = media.ExtractPDFJPEG(b); err != nil {
			if errors.Is(err, media.ErrVectorPDF) {
				return nil, DrawnPDF
			}
			return nil, "not found"
		}
	}
	if len(b) > media.MaxPhotoBytes {
		return nil, "not found"
	}
	return b, ""
}

// Take downloads one cover image and stores it as the item's cover: as a
// cache with its expiry for cache-only sources (LKP-130). It returns false
// and why when the image was not usable.
func (s *Service) Take(ctx context.Context, itemID, src, u, record string) (bool, string, error) {
	return s.take(ctx, itemID, src, u, record, 0, "")
}

// NotBigger: the image is no bigger than the small cover it would replace.
const NotBigger = "not bigger"

// take is Take for a cover run: with minPx set it replaces the item's small
// cover old only by an image clearly bigger (by a quarter), and deletes the
// old file.
func (s *Service) take(ctx context.Context, itemID, src, u, record string, minPx int, old string) (bool, string, error) {
	b, keep, why := s.download(ctx, src, u)
	if why != "" {
		return false, why, nil
	}
	px := media.PxOf(b)
	if minPx > 0 && px < minPx*5/4 {
		return false, NotBigger, nil
	}
	rel, err := s.Media.Save(b)
	if err != nil {
		return false, "not an image", nil // placeholder or broken image
	}
	if _, cached := CacheOnly[src]; cached {
		err = s.Catalog.SetCoverCached(ctx, identity.Actor{}, itemID, rel, src, record, u, s.Clock.Now().Add(keep))
	} else {
		err = s.Catalog.SetCoverFrom(ctx, identity.Actor{}, itemID, rel, src, record, u)
	}
	if err != nil {
		_ = s.Media.Remove(rel)
		return false, "", err
	}
	_ = s.Catalog.SetCoverPx(ctx, itemID, rel, px)
	if old != "" && old != rel {
		_ = s.Media.Remove(old)
	}
	return true, "", nil
}

// RefreshCached renews cached covers whose time is up (LKP-130): a fresh
// copy replaces the old file; when the source no longer has the image the
// cover is deleted and the item is back to "no cover"; when the source does
// not answer the file is deleted anyway and the source is asked again later.
// It returns how many covers it renewed and dropped.
func (s *Service) RefreshCached(ctx context.Context) (renewed, dropped int, err error) {
	due, err := s.Catalog.ExpiredCovers(ctx, 50)
	if err != nil {
		return 0, 0, err
	}
	for _, c := range due {
		if ctx.Err() != nil {
			return renewed, dropped, ctx.Err()
		}
		var b []byte
		var keep time.Duration
		why := "not found" // stored before covers were cached: no link to refresh from
		if c.ImageURL != "" {
			b, keep, why = s.download(ctx, c.Source, c.ImageURL)
		}
		var rel string
		if why == "" {
			if rel, err = s.Media.Save(b); err != nil {
				why = "not an image"
			}
		}
		switch {
		case why == "":
			ok, err := s.Catalog.RenewCover(ctx, c.ItemID, c.Path, rel, s.Clock.Now().Add(keep))
			if err != nil {
				_ = s.Media.Remove(rel)
				return renewed, dropped, err
			}
			if !ok {
				_ = s.Media.Remove(rel) // the cover changed meanwhile
			} else {
				renewed++
			}
		case final(why):
			if err := s.Catalog.DropCover(ctx, c.ItemID, c.Path, time.Time{}); err != nil {
				return renewed, dropped, err
			}
			dropped++
		default: // budget, pause, error: never keep the old copy longer
			if err := s.Catalog.DropCover(ctx, c.ItemID, c.Path, s.Clock.Now().Add(RetryAfter)); err != nil {
				return renewed, dropped, err
			}
			dropped++
		}
		if c.Path != "" {
			if err := s.Media.Remove(c.Path); err != nil && s.Log != nil {
				s.Log.Warn("cached cover not deleted", "err", err.Error())
			}
		}
	}
	return renewed, dropped, nil
}

// recordURL links the source record of a cover, for the licence notes.
func recordURL(src, isbn string) string {
	switch src {
	case "openlibrary":
		return "https://openlibrary.org/isbn/" + isbn
	case "googlebooks":
		return "https://books.google.com/books?vid=ISBN" + isbn
	case "eisbn":
		return "https://e-isbn.pl/IsbnWeb/start/search.html?isbn=" + isbn
	}
	return ""
}

func (s *Service) saveTried(ctx context.Context, itemID string, tried map[string]string) error {
	b, _ := json.Marshal(tried)
	return s.Catalog.SetCoverTried(ctx, itemID, string(b), time.Time{})
}

func (s *Service) markChecked(ctx context.Context, itemID string, tried map[string]string, now time.Time) error {
	b, _ := json.Marshal(tried)
	return s.Catalog.SetCoverTried(ctx, itemID, string(b), now)
}

// runs is the run life cycle (jobs.Runs) over cover_fetch_run.
func (s *Service) runs() *jobs.Runs {
	return &jobs.Runs{DB: s.DB, Clock: s.Clock, Jobs: s.Jobs, Log: s.Log, Table: "cover_fetch_run", Kind: JobKind,
		Busy: "A cover run is already going. Cancel it first.", None: "No cover run is going."}
}

// ClearTx deletes every "Fetch missing covers" run ("Clear all data", EXP-130).
func (s *Service) ClearTx(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM cover_fetch_run`)
	return err
}

// codeLookup reports whether a source finds items by code (else it only
// completes candidates).
func codeLookup(src string) bool {
	for _, p := range lookup.All() {
		if p.Info().Name == src {
			_, ok := p.(lookup.CodeLookup)
			return ok
		}
	}
	return false
}
