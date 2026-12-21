package lookup

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/secrets"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// SourceInfo is shown in Settings → Sources (WEB-050, LKP-090..100).
type SourceInfo struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
	Active   bool   `json:"active"`
	NeedsKey bool   `json:"needs_key"`
	KeySet   bool   `json:"key_set"`
	// KeyUnreadable: a key is saved but cannot be decrypted, e.g. in a
	// database restored on another NAS before the owner signed in (EXP-110).
	KeyUnreadable  bool   `json:"key_unreadable,omitempty"`
	KeyHint        string `json:"key_hint,omitempty"`
	FreeLimit      int    `json:"free_limit,omitempty"`
	Budget         int    `json:"budget,omitempty"`
	UsedToday      int    `json:"used_today"`
	PausedUntil    string `json:"paused_until,omitempty"`
	LastTestAt     string `json:"last_test_at,omitempty"`
	LastTestResult string `json:"last_test_result,omitempty"`
	// Media: the media families the source holds (books, music, films).
	Media       []mediatype.Family `json:"media"`
	Attribution string             `json:"attribution,omitempty"`
}

// Sources lists the sources; keys are never returned, only a hint for the owner.
func (s *Service) Sources(ctx context.Context, owner bool) []SourceInfo {
	var out []SourceInfo
	var names []string
	for _, p := range s.Providers {
		names = append(names, p.Info().Name)
	}
	for _, n := range s.Ordered(ctx, names) {
		p := s.provider(n)
		st := s.state(ctx, p.Info().Name)
		active, _ := s.enabled(ctx, p)
		si := SourceInfo{Name: p.Info().Name, Label: p.Info().Label, Enabled: !st.enabled.Valid || st.enabled.Bool, Active: active, NeedsKey: p.Info().NeedsKey,
			KeySet: st.keySealed != nil, FreeLimit: p.Info().DailyLimit, Budget: s.Budget(ctx, p.Info().Name), Attribution: p.Info().Attribution}
		si.Media = p.Info().Media
		if len(si.Media) == 0 {
			si.Media = []mediatype.Family{mediatype.Book}
		}
		si.KeyUnreadable = p.Info().NeedsKey && st.keySealed != nil && s.key(ctx, p) == ""
		if owner {
			si.KeyHint = st.keyHint.String
			si.PausedUntil = st.paused.String
			si.LastTestAt = st.testAt.String
			si.LastTestResult = st.testRes.String
			if s.UsedToday != nil {
				si.UsedToday = s.UsedToday(ctx, p.Info().Name)
			}
		}
		out = append(out, si)
	}
	return out
}

// SourceUpdate switches a source and sets its budget.
type SourceUpdate struct {
	Enabled *bool `json:"enabled"`
	Budget  *int  `json:"budget"`
}

// UpdateSource changes a source's switch or budget; the budget may be lowered
// but never raised above the free limit (LKP-070).
func (s *Service) UpdateSource(ctx context.Context, name string, u SourceUpdate) error {
	p := s.provider(name)
	if p == nil {
		return platform.NotFound("Unknown source.")
	}
	if u.Budget != nil && (*u.Budget < 0 || p.Info().DailyLimit > 0 && *u.Budget > p.Info().DailyLimit) {
		return platform.Invalid("budget_above_free_limit", fmt.Sprintf("The daily budget cannot be above the free limit (%d).", p.Info().DailyLimit))
	}
	_, err := s.DB.W.ExecContext(ctx, `INSERT INTO lookup_source_state (source, enabled, daily_budget) VALUES (?,?,?)
		ON CONFLICT(source) DO UPDATE SET enabled=COALESCE(excluded.enabled, enabled), daily_budget=COALESCE(excluded.daily_budget, daily_budget)`, name, u.Enabled, u.Budget)
	if err == nil {
		s.RefreshGuard(ctx)
	}
	return err
}

// SetCredential stores (or with "" clears) the owner's key for a source.
func (s *Service) SetCredential(ctx context.Context, name, secret string) error {
	p := s.provider(name)
	if p == nil || !p.Info().NeedsKey {
		return platform.Invalid("no_key_needed", "This source does not use a key.")
	}
	secret = strings.TrimSpace(secret)
	if secret == "" {
		_, err := s.DB.W.ExecContext(ctx, `DELETE FROM lookup_credential WHERE source=?`, name)
		s.RefreshGuard(ctx)
		return err
	}
	if len(secret) > 500 {
		return platform.Invalid("key_too_long", "The key is too long.")
	}
	sealed, err := s.Box.Seal(secret)
	if err != nil {
		return err
	}
	_, err = s.DB.W.ExecContext(ctx, `INSERT OR REPLACE INTO lookup_credential VALUES (?,?,?,?)`, name, sealed, secrets.Hint(secret), storage.Now(s.Clock.Now()))
	s.RefreshGuard(ctx)
	return err
}

// Test makes one request with a known code and reports in plain words (LKP-100).
func (s *Service) Test(ctx context.Context, name string) (string, error) {
	p := s.provider(name)
	if p == nil {
		return "", platform.NotFound("Unknown source.")
	}
	var msg string
	if p.Info().NeedsKey && s.key(ctx, p) == "" {
		msg = "No key is set. Enter the key first."
	} else {
		// bypass the cache: a test must reach the source
		f := s.Fetcher
		if hf, ok := f.(*HTTPFetcher); ok {
			_, err := hf.DB.W.ExecContext(ctx, `DELETE FROM lookup_cache WHERE provider=?`, name)
			platform.BestEffort("clear "+name+" cache", err)
		}
		cctx, cancel := context.WithTimeout(ctx, timeoutOf(p))
		var recs []Record
		var err error
		switch q := p.(type) {
		case CodeLookup:
			c, _ := Normalize(p.Info().TestCode)
			recs, err = q.Lookup(cctx, f, c, s.key(ctx, p))
		case Searcher:
			recs, err = q.Search(cctx, f, p.Info().TestQuery, s.key(ctx, p))
		case CatNoLookup:
			recs, err = q.LookupCatNo(cctx, f, p.Info().TestCode, s.key(ctx, p))
		case Enricher:
			in := p.Info()
			m := Merged{Record: Record{Title: in.TestQuery.Title, Identifiers: in.TestIDs}}
			recs, err = q.Enrich(cctx, f, m, s.key(ctx, p))
		}
		cancel()
		host := p.Info().Hosts[0]
		switch {
		case err == nil && len(recs) > 0:
			msg = fmt.Sprintf("Connected. Found \"%s\".", recs[0].Title)
			if b := s.Budget(ctx, name); b > 0 && s.UsedToday != nil {
				msg += fmt.Sprintf(" Used today: %d of %d.", s.UsedToday(ctx, name), b)
			}
		case err == nil:
			msg = "Connected, but the test record was not found."
		case strings.Contains(err.Error(), "HTTP 401") || strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), "HTTP 400"):
			msg = "The key was rejected (" + reHTTP.FindString(err.Error()) + "). Check that it was copied completely."
		case errors.Is(err, ErrPaused):
			msg = "Limit reached (HTTP 429). The source is paused; it will be asked again later."
		case errors.Is(err, ErrBudget):
			msg = "Today's budget is used up. It resets at midnight."
		case errors.Is(err, ErrNotAllowed):
			msg = "Outbound connections are switched off (offline mode) or this source is disabled."
		default:
			msg = "Could not reach " + host + " (" + shortErr(err) + "). Check the NAS's internet connection."
		}
	}
	_, err := s.DB.W.ExecContext(ctx, `INSERT INTO lookup_source_state (source, last_test_at, last_test_result) VALUES (?,?,?)
		ON CONFLICT(source) DO UPDATE SET last_test_at=excluded.last_test_at, last_test_result=excluded.last_test_result`, name, storage.Now(s.Clock.Now()), msg)
	return msg, err
}

func shortErr(err error) string {
	if isTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	s := err.Error()
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// AllowedHosts are the hosts of active sources (LKP-110).
func (s *Service) AllowedHosts(ctx context.Context) []string {
	var hosts []string
	for _, p := range s.Providers {
		if ok, _ := s.enabled(ctx, p); ok {
			hosts = append(append(hosts, p.Info().Hosts...), p.Info().SharedHosts...)
		}
	}
	return hosts
}

// RefreshGuard updates the allow-list after a settings change.
func (s *Service) RefreshGuard(ctx context.Context) {
	if s.Guard != nil {
		s.Guard.SetHosts(s.AllowedHosts(ctx), s.offline(ctx))
	}
}

// Keys returns the owner's API keys in plain text, only for an export the
// owner asked to include them in (EXP-140). Keys that cannot be read (a
// restore whose key file is not unlocked yet) are left out.
func (s *Service) Keys(ctx context.Context) ([]storage.Row, error) {
	rows, err := s.DB.R.QueryContext(ctx, `SELECT source, secret_enc FROM lookup_credential ORDER BY source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.Row{}
	for rows.Next() {
		var src string
		var sealed []byte
		if err := rows.Scan(&src, &sealed); err != nil {
			return nil, err
		}
		if s.Box == nil {
			continue
		}
		if k, err := s.Box.Open(sealed); err == nil && k != "" {
			out = append(out, storage.Row{"source": src, "key": k})
		}
	}
	return out, rows.Err()
}
