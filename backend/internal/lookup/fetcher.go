package lookup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Errors that make the chain skip a source for now.
var (
	ErrBudget = errors.New("daily budget used up")
	ErrPaused = errors.New("source paused after 429/503")
)

// CacheTTL is how long open-source responses are kept (LKP-060).
const CacheTTL = 30 * 24 * time.Hour

// HTTPFetcher fetches through the allow-listed client with cache, a per-source
// minimum interval, a daily budget and back-off (LKP-060..080).
type HTTPFetcher struct {
	DB       *storage.DB
	Client   *http.Client
	Clock    platform.Clock
	Interval time.Duration           // default minimum time between requests to one source (1 s)
	Budget   func(source string) int // daily budget; 0 = unlimited
	// Intervals overrides Interval for one source, e.g. Open Library covers:
	// 100 per 5 minutes per IP, so one every 4 s (design 09).
	Intervals map[string]time.Duration
	// TTL: how long a source's answers are kept, when its terms allow less
	// than CacheTTL (Info.CacheTTL; Discogs 6 hours). nil = CacheTTL.
	TTL   func(source string) time.Duration
	mu    sync.Mutex
	next  map[string]time.Time
	locks map[string]chan struct{} // one request at a time per source
}

func (f *HTTPFetcher) sourceLock(source string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.locks == nil {
		f.locks = map[string]chan struct{}{}
		f.next = map[string]time.Time{}
	}
	l, ok := f.locks[source]
	if !ok {
		l = make(chan struct{}, 1)
		f.locks[source] = l
	}
	return l
}

// cacheKey hides API keys: the URL without the key parameter, hashed.
func cacheKey(raw string) string {
	u, err := url.Parse(raw)
	if err == nil {
		q := u.Query()
		q.Del("key")     // Google Books
		q.Del("api_key") // TMDB
		u.RawQuery = q.Encode()
		raw = u.String()
	}
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// Get returns a cached response or performs the request within the limits.
func (f *HTTPFetcher) Get(ctx context.Context, source, rawURL string, header map[string]string) (int, []byte, error) {
	key := cacheKey(rawURL)
	now := f.Clock.Now()
	var status int
	var body []byte
	err := f.DB.R.QueryRowContext(ctx, `SELECT status, body FROM lookup_cache WHERE provider=? AND key=? AND expires_at > ?`, source, key, storage.Now(now)).Scan(&status, &body)
	if err == nil {
		return status, body, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, nil, err
	}
	status, body, _, err = f.fetch(ctx, source, rawURL, header, now)
	if err != nil {
		return status, nil, err
	}
	ttl := CacheTTL
	if f.TTL != nil {
		if t := f.TTL(source); t > 0 && t < ttl {
			ttl = t
		}
	}
	if status == 200 || status == 404 {
		_, err := f.DB.W.ExecContext(ctx, `INSERT OR REPLACE INTO lookup_cache VALUES (?,?,?,?,?,?)`, source, key, status, body,
			storage.Now(now), storage.Now(now.Add(ttl)))
		platform.BestEffort("cache "+source+" answer", err)
	}
	return status, body, nil
}

// Post sends a POST request (GraphQL sources: Hardcover) through the same
// cache, limits and allow-list as Get; the cache key covers the body too.
func (f *HTTPFetcher) Post(ctx context.Context, source, rawURL string, header map[string]string, body []byte) (int, []byte, error) {
	h := sha256.Sum256(append([]byte(cacheKey(rawURL)+"\x00"), body...))
	key := hex.EncodeToString(h[:])
	now := f.Clock.Now()
	var status int
	var out []byte
	err := f.DB.R.QueryRowContext(ctx, `SELECT status, body FROM lookup_cache WHERE provider=? AND key=? AND expires_at > ?`, source, key, storage.Now(now)).Scan(&status, &out)
	if err == nil {
		return status, out, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, nil, err
	}
	status, out, _, err = f.do(ctx, source, http.MethodPost, rawURL, header, body, now)
	if err != nil {
		return status, nil, err
	}
	ttl := CacheTTL
	if f.TTL != nil {
		if t := f.TTL(source); t > 0 && t < ttl {
			ttl = t
		}
	}
	if status == 200 {
		_, err := f.DB.W.ExecContext(ctx, `INSERT OR REPLACE INTO lookup_cache VALUES (?,?,?,?,?,?)`, source, key, status, out,
			storage.Now(now), storage.Now(now.Add(ttl)))
		platform.BestEffort("cache "+source+" image", err)
	}
	return status, out, nil
}

// Download fetches without the response cache (cover images are stored by
// the media store, not in the lookup cache), within the same limits.
func (f *HTTPFetcher) Download(ctx context.Context, source, rawURL string) (int, []byte, error) {
	status, body, _, err := f.fetch(ctx, source, rawURL, nil, f.Clock.Now())
	return status, body, err
}

// DownloadCached fetches an image that may only be kept as a cache (Google
// Books, Discogs: LKP-130). It also returns how long the image may be kept,
// from the response's cache headers (CacheKeep).
func (f *HTTPFetcher) DownloadCached(ctx context.Context, source, rawURL string) (int, []byte, time.Duration, error) {
	status, body, h, err := f.fetch(ctx, source, rawURL, nil, f.Clock.Now())
	if err != nil {
		return status, nil, 0, err
	}
	return status, body, CacheKeep(h, f.Clock.Now()), nil
}

// DefaultCacheKeep is how long a cached image is kept when the response says
// nothing about caching: Google's cover images say max-age=86400.
const DefaultCacheKeep = 24 * time.Hour

// CacheKeep reads how long a response may be kept: Cache-Control max-age
// (s-maxage is for shared caches and ignored), else Expires against Date;
// no-store and no-cache mean not at all; neither header, DefaultCacheKeep.
func CacheKeep(h http.Header, now time.Time) time.Duration {
	if h == nil {
		return DefaultCacheKeep
	}
	cc := strings.ToLower(strings.Join(h.Values("Cache-Control"), ","))
	for d := range strings.SplitSeq(cc, ",") {
		d = strings.TrimSpace(d)
		switch {
		case d == "no-store" || d == "no-cache":
			return 0
		case strings.HasPrefix(d, "max-age="):
			n, err := strconv.Atoi(strings.Trim(strings.TrimPrefix(d, "max-age="), `"`))
			if err != nil || n < 0 {
				return 0
			}
			return time.Duration(n) * time.Second
		}
	}
	if e := h.Get("Expires"); e != "" {
		t, err := http.ParseTime(e)
		if err != nil {
			return 0 // an invalid Expires means already expired (RFC 9111)
		}
		base := now
		if d, err := http.ParseTime(h.Get("Date")); err == nil {
			base = d
		}
		if t.After(base) {
			return t.Sub(base)
		}
		return 0
	}
	return DefaultCacheKeep
}

func (f *HTTPFetcher) fetch(ctx context.Context, source, rawURL string, header map[string]string, now time.Time) (int, []byte, http.Header, error) {
	return f.do(ctx, source, http.MethodGet, rawURL, header, nil, now)
}

func (f *HTTPFetcher) do(ctx context.Context, source, method, rawURL string, header map[string]string, reqBody []byte, now time.Time) (int, []byte, http.Header, error) {
	if err := f.checkPaused(ctx, source, now); err != nil {
		return 0, nil, nil, err
	}
	// one request at a time per source, at least Interval apart (LKP-070)
	// waiting for the turn respects the caller's time limit, so a queue of
	// lookups (fast scanning, a cover run) cannot hold a request past it
	l := f.sourceLock(source)
	select {
	case l <- struct{}{}:
	case <-ctx.Done():
		return 0, nil, nil, ctx.Err()
	}
	defer func() { <-l }()
	f.mu.Lock()
	wait := time.Until(f.next[source])
	f.mu.Unlock()
	if wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return 0, nil, nil, ctx.Err()
		case <-t.C:
		}
	}
	if err := f.useBudget(ctx, source); err != nil {
		return 0, nil, nil, err
	}
	interval := f.Interval
	if interval == 0 {
		interval = time.Second
	}
	if d, ok := f.Intervals[source]; ok {
		interval = d
	}
	defer func() {
		f.mu.Lock()
		if n := time.Now().Add(interval); n.After(f.next[source]) {
			f.next[source] = n
		}
		f.mu.Unlock()
	}()
	var rd io.Reader
	if reqBody != nil {
		rd = bytes.NewReader(reqBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return 0, nil, nil, platform.WithoutURL(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		// the address can hold an API key, and this error is shown (LKP-090)
		return 0, nil, nil, platform.WithoutURL(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return 0, nil, nil, err
	}
	// Open Library covers answer 403 when the per-IP limit is passed.
	if resp.StatusCode == 429 || resp.StatusCode == 503 || (resp.StatusCode == 403 && f.Intervals[source] > 0) {
		f.backOff(ctx, source, resp.Header.Get("Retry-After"))
		return resp.StatusCode, nil, resp.Header, fmt.Errorf("%w: HTTP %d", ErrPaused, resp.StatusCode)
	}
	f.resetBackoff(ctx, source)
	// Discogs counts requests per minute and says how many are left
	// (LKP-070): at 0 the source waits a minute instead of being refused
	if rem := resp.Header.Get("X-Discogs-Ratelimit-Remaining"); rem == "0" {
		f.mu.Lock()
		f.next[source] = time.Now().Add(time.Minute)
		f.mu.Unlock()
	}
	return resp.StatusCode, body, resp.Header, nil
}

func (f *HTTPFetcher) checkPaused(ctx context.Context, source string, now time.Time) error {
	var until sql.NullString
	_ = f.DB.R.QueryRowContext(ctx, `SELECT paused_until FROM lookup_source_state WHERE source=?`, source).Scan(&until)
	if until.Valid && until.String > storage.Now(now) {
		return ErrPaused
	}
	return nil
}

func (f *HTTPFetcher) useBudget(ctx context.Context, source string) error {
	budget := 0
	if f.Budget != nil {
		budget = f.Budget(source)
	}
	day := f.Clock.Now().Local().Format("2006-01-02")
	tx, err := f.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var used int
	_ = tx.QueryRowContext(ctx, `SELECT used FROM lookup_source_budget WHERE source=? AND day=?`, source, day).Scan(&used)
	if budget > 0 && used >= budget {
		return ErrBudget
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO lookup_source_budget VALUES (?,?,1) ON CONFLICT(source, day) DO UPDATE SET used=used+1`, source, day); err != nil {
		return err
	}
	return tx.Commit()
}

// backOff pauses a source: Retry-After if given, else doubling from 30 s up to 1 h (LKP-080).
func (f *HTTPFetcher) backOff(ctx context.Context, source, retryAfter string) {
	var prev int
	_ = f.DB.R.QueryRowContext(ctx, `SELECT backoff_seconds FROM lookup_source_state WHERE source=?`, source).Scan(&prev)
	secs := min(max(prev*2, 30), 3600)
	if n, err := strconv.Atoi(retryAfter); err == nil && n > 0 {
		secs = n
	} else if t, err := http.ParseTime(retryAfter); err == nil {
		if d := int(time.Until(t).Seconds()); d > 0 {
			secs = d
		}
	}
	until := f.Clock.Now().Add(time.Duration(secs) * time.Second)
	_, err := f.DB.W.ExecContext(ctx, `INSERT INTO lookup_source_state (source, paused_until, backoff_seconds) VALUES (?,?,?)
		ON CONFLICT(source) DO UPDATE SET paused_until=excluded.paused_until, backoff_seconds=excluded.backoff_seconds`, source, storage.Now(until), secs)
	platform.BestEffort("pause "+source, err)
}

func (f *HTTPFetcher) resetBackoff(ctx context.Context, source string) {
	_, err := f.DB.W.ExecContext(ctx, `UPDATE lookup_source_state SET backoff_seconds=0, paused_until=NULL WHERE source=? AND backoff_seconds > 0`, source)
	platform.BestEffort("unpause "+source, err)
}

// UsedToday returns today's request count of a source.
func (f *HTTPFetcher) UsedToday(ctx context.Context, source string) int {
	var used int
	_ = f.DB.R.QueryRowContext(ctx, `SELECT used FROM lookup_source_budget WHERE source=? AND day=?`, source, f.Clock.Now().Local().Format("2006-01-02")).Scan(&used)
	return used
}
