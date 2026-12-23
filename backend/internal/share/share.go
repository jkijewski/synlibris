// Package share is the shared-lists module (SHARE-010..100, design 06 and
// 15): family members create a time-limited link to the family library, the
// phone shows it as a QR code, and anonymous visitors open a read-only list
// on the share listener. Only an allow-listed set of publication fields ever
// leaves the NAS, and items marked "never expose" never do.
package share

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/settings"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Kinds of shared list (SHARE-010).
const (
	KindLibrary  = "library"
	KindWishlist = "wishlist"
)

// Validities offered on the phone for the library (SHARE-020); 30 days is
// the maximum.
var Validities = []string{"2h", "evening", "1d", "7d", "30d"}

// WishValidities are offered for a wishlist, which is just a list of wishes
// and may live longer (SHARE-020): 1, 7, 30 or 60 days.
var WishValidities = []string{"1d", "7d", "30d", "60d"}

// WishDefaultValidity is preselected for a wishlist.
const WishDefaultValidity = "30d"

// MaxValidity is the longest a library link can live (SHARE-020).
const MaxValidity = 30 * 24 * time.Hour

// MaxWishValidity is the longest a wishlist link can live.
const MaxWishValidity = 60 * 24 * time.Hour

// Wished is an open wishlist entry as a shared wishlist may show it.
type Wished struct {
	MediaType, Title, People, Publisher, Edition, Format, Note, Code string
	Year, Priority                                                   int
	CoverPath                                                        string
}

// Options are the presentation settings (SHARE-030). The saved defaults
// apply with one tap; a share may override them without changing them.
type Options struct {
	Lent     string   `json:"lent"`               // show (marked "currently lent", no name) or hide
	Borrowed bool     `json:"borrowed"`           // include items borrowed from others
	Former   bool     `json:"former"`             // include sold or given-away items
	Media    []string `json:"media"`              // media types; empty = all
	Covers   bool     `json:"covers"`             // show small covers
	Validity string   `json:"validity,omitempty"` // default validity (defaults only)
}

// DefaultOptions are the design's defaults (design 06 "Presentation settings").
func DefaultOptions() Options {
	return Options{Lent: "show", Media: []string{}, Covers: true, Validity: "evening"}
}

func (o *Options) check() error {
	if o.Lent == "" {
		o.Lent = "show"
	}
	if o.Lent != "show" && o.Lent != "hide" {
		return platform.Invalid("bad_option", "Lent-out items are either shown or hidden.")
	}
	if o.Media == nil {
		o.Media = []string{}
	}
	for _, m := range o.Media {
		if !mediatype.Valid(m) {
			return platform.Invalid("bad_media", "Unknown media type: "+m)
		}
	}
	if o.Validity == "" {
		o.Validity = "evening"
	}
	if !slices.Contains(Validities, o.Validity) {
		return platform.Invalid("bad_validity", "Choose 2 hours, the evening, 1 day, 7 days or 30 days.")
	}
	return nil
}

// Service creates, lists and serves shares.
type Service struct {
	DB       *storage.DB
	Clock    platform.Clock
	Settings *settings.Store
	Catalog  *catalog.Service
	// Wishes lists a person's open wishlist entries (set by the app, so this
	// module does not read the wishlist's tables).
	Wishes func(ctx context.Context, userID string) ([]Wished, error)

	mu    sync.Mutex
	lists map[string]cached // share id → last built list (covers by position)
}

type cached struct {
	at     time.Time
	covers []string // cover path per position (1-based index - 1), "" = none
}

// Info is one active share as listed in the apps (SHARE-040). It never
// carries the token or the link.
type Info struct {
	ID           string  `json:"id"`
	Kind         string  `json:"kind"`
	Options      Options `json:"options"`
	CreatedBy    string  `json:"created_by"`
	CreatedByMe  bool    `json:"created_by_me"`
	CreatedAt    string  `json:"created_at"`
	ExpiresAt    string  `json:"expires_at"`
	OpenCount    int     `json:"open_count"`
	LastOpenedAt string  `json:"last_opened_at,omitempty"`
}

// Created is the answer to a new share: the phone shows QR as a full-screen
// image (SHARE-040). A library link is never sent to the phone as text; a
// wishlist link is, for its Copy link button (SHARE-045).
type Created struct {
	Info
	QRText string `json:"-"`              // the link, for the QR image
	Link   string `json:"link,omitempty"` // wishlists only
}

// CreateInput is POST /api/v1/shares.
type CreateInput struct {
	Kind     string `json:"kind"`
	Validity string `json:"validity"`
	// UTCOffsetMinutes is the phone's offset from UTC, so "the evening" ends
	// at the phone's midnight.
	UTCOffsetMinutes int      `json:"utc_offset_minutes"`
	Options          *Options `json:"options"` // nil = saved defaults
}

const tsLayout = "2006-01-02T15:04:05Z"

func ts(t time.Time) string { return t.UTC().Format(tsLayout) }

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// newToken returns 128 random bits, base64url without padding (SHARE-100).
func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// ValidTokenShape reports whether s could be a token (22 base64url chars).
func ValidTokenShape(s string) bool {
	if len(s) != 22 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// Expiry returns when a share created at now with validity v ends. The
// evening ends at the next midnight in the phone's time zone (SHARE-020).
func Expiry(now time.Time, v string, offsetMin int) (time.Time, error) {
	switch v {
	case "2h":
		return now.Add(2 * time.Hour), nil
	case "evening":
		if offsetMin < -14*60 || offsetMin > 14*60 {
			return time.Time{}, platform.Invalid("bad_offset", "The phone's time zone offset is out of range.")
		}
		loc := time.FixedZone("phone", offsetMin*60)
		l := now.In(loc)
		midnight := time.Date(l.Year(), l.Month(), l.Day()+1, 0, 0, 0, 0, loc)
		return midnight.UTC(), nil
	case "1d":
		return now.Add(24 * time.Hour), nil
	case "7d":
		return now.Add(7 * 24 * time.Hour), nil
	case "30d":
		return now.Add(MaxValidity), nil
	case "60d":
		return now.Add(MaxWishValidity), nil
	}
	return time.Time{}, platform.Invalid("bad_validity", "Choose 2 hours, the evening, 1 day, 7 days or 30 days.")
}

// Defaults returns the person's saved presentation defaults.
func (s *Service) Defaults(ctx context.Context, a identity.Actor) (Options, error) {
	o := DefaultOptions()
	var raw string
	err := s.DB.R.QueryRowContext(ctx, `SELECT json FROM share_defaults WHERE user_id=?`, a.UserID).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return o, err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &o)
		_ = o.check()
	}
	return o, nil
}

// PutDefaults saves the person's presentation defaults.
func (s *Service) PutDefaults(ctx context.Context, a identity.Actor, o Options) (Options, error) {
	if !a.CanEdit() {
		return o, platform.Forbidden("Only the owner and family members can share lists.")
	}
	if err := o.check(); err != nil {
		return o, err
	}
	b, _ := json.Marshal(o)
	_, err := s.DB.W.ExecContext(ctx, `INSERT OR REPLACE INTO share_defaults VALUES (?, ?)`, a.UserID, string(b))
	return o, err
}

// LinkBase returns https://<address>:<share port>/s/ (SHARE-090): the remote
// address when the owner set one, so the same link works at home and away.
func LinkBase(c settings.Connection) string {
	addr := c.RemoteAddress
	if addr == "" {
		addr = c.LocalAddress
	}
	if addr == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d/s/", addr, c.SharePort)
}

// Create makes a new share (SHARE-010, SHARE-020).
func (s *Service) Create(ctx context.Context, a identity.Actor, in CreateInput) (*Created, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can share lists.")
	}
	conn := s.Settings.Connection(ctx)
	if !conn.SharesEnabled {
		return nil, &platform.Error{Kind: platform.ErrConflict, Code: "shares_off", Message: "Shared lists are off. The owner can turn them on in the web UI: Settings → Connection → Shared lists."}
	}
	base := LinkBase(conn)
	if base == "" {
		return nil, &platform.Error{Kind: platform.ErrConflict, Code: "no_address", Message: "The owner has not set the NAS address yet (web UI: Settings → Connection)."}
	}
	def, err := s.Defaults(ctx, a)
	if err != nil {
		return nil, err
	}
	opts := def
	maxValid := MaxValidity
	switch in.Kind {
	case "", KindLibrary:
		in.Kind = KindLibrary
		if in.Options != nil {
			opts = *in.Options
			opts.Validity = def.Validity
		}
		if in.Validity == "" {
			in.Validity = def.Validity
		}
		if !slices.Contains(Validities, in.Validity) {
			return nil, platform.Invalid("bad_validity", "Choose 2 hours, the evening, 1 day, 7 days or 30 days.")
		}
	case KindWishlist:
		// the whole wishlist, always: the library options do not apply
		opts = Options{Lent: "hide", Media: []string{}, Covers: true, Validity: def.Validity}
		if in.Validity == "" {
			in.Validity = WishDefaultValidity
		}
		if !slices.Contains(WishValidities, in.Validity) {
			return nil, platform.Invalid("bad_validity", "Choose 1, 7, 30 or 60 days.")
		}
		maxValid = MaxWishValidity
	default:
		return nil, platform.Invalid("bad_kind", "A shared list is the library or your wishlist.")
	}
	if err := opts.check(); err != nil {
		return nil, err
	}
	now := s.Clock.Now().UTC().Truncate(time.Second)
	exp, err := Expiry(now, in.Validity, in.UTCOffsetMinutes)
	if err != nil {
		return nil, err
	}
	if exp.Sub(now) > maxValid {
		exp = now.Add(maxValid)
	}
	tok := newToken()
	id := platform.NewID()
	stored := opts
	stored.Validity = ""
	ob, _ := json.Marshal(stored)
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO share_link (id, token_hash, kind, options, created_by, created_at, expires_at) VALUES (?,?,?,?,?,?,?)`,
		id, hashToken(tok), in.Kind, string(ob), a.UserID, ts(now), ts(exp)); err != nil {
		return nil, err
	}
	// history: who created which kind of share and until when (SHARE-010, FAM-040)
	if err := audit.Record(ctx, tx, now, a, "share", id, "", "create", nil, map[string]any{"kind": in.Kind, "expires_at": ts(exp)}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	c := &Created{
		Info:   Info{ID: id, Kind: in.Kind, Options: stored, CreatedBy: a.Name, CreatedByMe: true, CreatedAt: ts(now), ExpiresAt: ts(exp)},
		QRText: base + tok,
	}
	if in.Kind == KindWishlist {
		c.Link = c.QRText
	}
	return c, nil
}

// List returns the valid shares: the person's own, or all for the owner (SHARE-040).
func (s *Service) List(ctx context.Context, a identity.Actor) ([]Info, error) {
	q := `SELECT l.id, l.kind, l.options, COALESCE(u.name,''), l.created_by, l.created_at, l.expires_at, l.open_count, COALESCE(l.last_opened_at,'')
		FROM share_link l JOIN identity_user u ON u.id=l.created_by AND u.deleted_at IS NULL
		WHERE l.revoked_at IS NULL AND l.expires_at > ?`
	args := []any{ts(s.Clock.Now())}
	if !a.IsOwner() {
		q += ` AND l.created_by=?`
		args = append(args, a.UserID)
	}
	rows, err := s.DB.R.QueryContext(ctx, q+` ORDER BY l.expires_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Info{}
	for rows.Next() {
		var in Info
		var opts, by string
		if err := rows.Scan(&in.ID, &in.Kind, &opts, &in.CreatedBy, &by, &in.CreatedAt, &in.ExpiresAt, &in.OpenCount, &in.LastOpenedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(opts), &in.Options)
		if in.Options.Media == nil {
			in.Options.Media = []string{}
		}
		in.CreatedByMe = by == a.UserID
		out = append(out, in)
	}
	return out, rows.Err()
}

// Revoke stops a share at once (Stop sharing, SHARE-020): the creator's own,
// or any for the owner.
func (s *Service) Revoke(ctx context.Context, a identity.Actor, id string) error {
	var by string
	err := s.DB.R.QueryRowContext(ctx, `SELECT created_by FROM share_link WHERE id=? AND revoked_at IS NULL`, id).Scan(&by)
	if errors.Is(err, sql.ErrNoRows) {
		return platform.NotFound("No such shared list.")
	}
	if err != nil {
		return err
	}
	if by != a.UserID && !a.IsOwner() {
		return platform.NotFound("No such shared list.")
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE share_link SET revoked_at=? WHERE id=? AND revoked_at IS NULL`, ts(now), id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, now, a, "share", id, "", "revoke", nil, nil); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.lists, id)
	s.mu.Unlock()
	return nil
}

// Link is a valid share found by its token.
type Link struct {
	ID        string
	Kind      string
	Options   Options
	CreatedBy string
	ExpiresAt string
}

// UserRemoved ends every share a removed family member made, in the
// transaction that removes them (ACC-040, SHARE-020).
func (s *Service) UserRemoved(ctx context.Context, tx *sql.Tx, now time.Time, userID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE share_link SET revoked_at=? WHERE created_by=? AND revoked_at IS NULL`, ts(now), userID)
	return err
}

// Resolve finds a valid share by token; ok is false for a wrong, expired or
// revoked token, and for one whose creator was removed, alike (SHARE-100).
func (s *Service) Resolve(ctx context.Context, token string) (Link, bool) {
	var l Link
	if !ValidTokenShape(token) {
		return l, false
	}
	var opts string
	err := s.DB.R.QueryRowContext(ctx, `SELECT l.id, l.kind, l.options, l.created_by, l.expires_at FROM share_link l
		JOIN identity_user u ON u.id=l.created_by AND u.deleted_at IS NULL
		WHERE l.token_hash=? AND l.revoked_at IS NULL AND l.expires_at > ?`, hashToken(token), ts(s.Clock.Now())).Scan(&l.ID, &l.Kind, &opts, &l.CreatedBy, &l.ExpiresAt)
	if err != nil {
		return l, false
	}
	_ = json.Unmarshal([]byte(opts), &l.Options)
	return l, true
}

// AnyValid reports whether at least one share is valid and shared lists are
// on; otherwise the share listener serves nothing (SHARE-080).
func (s *Service) AnyValid(ctx context.Context) bool {
	if !s.Settings.Connection(ctx).SharesEnabled {
		return false
	}
	var n int
	err := s.DB.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM share_link l JOIN identity_user u ON u.id=l.created_by AND u.deleted_at IS NULL
		WHERE l.revoked_at IS NULL AND l.expires_at > ?`, ts(s.Clock.Now())).Scan(&n)
	return err == nil && n > 0
}

// Opened counts one visit; nothing about the visitor is stored (SHARE-100).
func (s *Service) Opened(ctx context.Context, id string) {
	_, err := s.DB.W.ExecContext(ctx, `UPDATE share_link SET open_count=open_count+1, last_opened_at=? WHERE id=?`, ts(s.Clock.Now()), id)
	platform.BestEffort("share open count", err)
}

// ---- the list visitors see

// Entry is one item on a shared list. These are the only fields that leave
// the NAS (SHARE-050 allow-list): adding a database column cannot leak it.
type Entry struct {
	Title     string `json:"title"`
	People    string `json:"people,omitempty"`
	Year      int    `json:"year,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Media     string `json:"media"`
	Format    string `json:"format,omitempty"`
	Cover     int    `json:"cover,omitempty"` // position n of /s/{token}/c/{n}.jpg; 0 = placeholder
	Lent      bool   `json:"lent,omitempty"`  // "currently lent", never to whom
	// wishlists only (SHARE-050): priority 1–3, edition, the wisher's note,
	// the ISBN/EAN and a "Where to buy" web search for it
	Priority int    `json:"priority,omitempty"`
	Edition  string `json:"edition,omitempty"`
	Note     string `json:"note,omitempty"`
	Code     string `json:"code,omitempty"`
	Buy      string `json:"buy,omitempty"`
}

// List is the JSON a share page loads (SHARE-060).
type List struct {
	Kind        string   `json:"kind"`
	Title       string   `json:"title"`
	ExpiresAt   string   `json:"expires_at"`
	GeneratedAt string   `json:"generated_at"`
	Items       []Entry  `json:"items"`
	Notices     []string `json:"notices,omitempty"` // cover attribution the sources ask for
}

// Cover licence notices shown on the page where a source requires one
// (design 09 "Cover licence notes").
var notices = map[string]string{
	"googlebooks": "Some covers: powered by Google Books.",
	"tmdb":        "Some posters from TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB.",
}

// Build generates the list of a share from the current catalogue.
func (s *Service) Build(ctx context.Context, l Link) (*List, error) {
	if l.Kind == KindWishlist {
		return s.buildWishlist(ctx, l)
	}
	out := &List{Kind: l.Kind, Title: "Our library", ExpiresAt: l.ExpiresAt, GeneratedAt: ts(s.Clock.Now()), Items: []Entry{}}
	now := s.Clock.Now()
	// never_expose items and deleted ones are filtered here on the NAS and
	// cannot be included by any option (SHARE-050)
	items, err := s.Catalog.Shareables(ctx)
	if err != nil {
		return nil, err
	}
	var covers []string
	seen := map[string]bool{}
	for _, it := range items {
		e := Entry{Media: it.MediaType, Title: it.Title, Year: it.Year, Publisher: it.Publisher, Format: it.Format, People: it.People}
		include, lent := Includes(l.Options, e.Media, it.Statuses)
		if !include {
			continue
		}
		e.Lent = lent
		if it.Subtitle != "" {
			e.Title += ": " + it.Subtitle
		}
		if l.Options.Covers && it.CoverPath != "" && coverShareable(it.CoverSource, it.CoverExpiresAt, now) {
			covers = append(covers, it.CoverPath)
			e.Cover = len(covers)
			if n, ok := notices[it.CoverSource]; ok && !seen[it.CoverSource] {
				seen[it.CoverSource] = true
				out.Notices = append(out.Notices, n)
			}
		}
		out.Items = append(out.Items, e)
	}
	slices.Sort(out.Notices)
	s.mu.Lock()
	if s.lists == nil {
		s.lists = map[string]cached{}
	}
	s.lists[l.ID] = cached{at: now, covers: covers}
	s.mu.Unlock()
	return out, nil
}

// buildWishlist is the creator's open wishlist, all of it, by priority.
func (s *Service) buildWishlist(ctx context.Context, l Link) (*List, error) {
	now := s.Clock.Now()
	out := &List{Kind: l.Kind, Title: "Wishlist", ExpiresAt: l.ExpiresAt, GeneratedAt: ts(now), Items: []Entry{}}
	var name string
	_ = s.DB.R.QueryRowContext(ctx, `SELECT COALESCE(name,'') FROM identity_user WHERE id=?`, l.CreatedBy).Scan(&name)
	if name != "" && name != "removed account" {
		out.Title = name + "'s wishlist"
	}
	var ws []Wished
	if s.Wishes != nil {
		var err error
		if ws, err = s.Wishes(ctx, l.CreatedBy); err != nil {
			return nil, err
		}
	}
	var covers []string
	for _, w := range ws {
		e := Entry{Media: w.MediaType, Title: w.Title, People: w.People, Year: w.Year, Publisher: w.Publisher, Format: w.Format,
			Priority: w.Priority, Edition: w.Edition, Note: w.Note, Code: w.Code, Buy: BuyLink(w)}
		if w.CoverPath != "" {
			covers = append(covers, w.CoverPath)
			e.Cover = len(covers)
		}
		out.Items = append(out.Items, e)
	}
	s.mu.Lock()
	if s.lists == nil {
		s.lists = map[string]cached{}
	}
	s.lists[l.ID] = cached{at: now, covers: covers}
	s.mu.Unlock()
	return out, nil
}

// BuyLink is a "Where to buy" web search: the ISBN or
// EAN, or title and people when there is no code. The visitor's browser
// opens it; the NAS never calls it.
func BuyLink(w Wished) string {
	q := w.Code
	if q == "" {
		q = strings.TrimSpace(w.Title + " " + w.People)
	}
	if q == "" {
		return ""
	}
	return "https://www.google.com/search?q=" + url.QueryEscape(q)
}

// coverShareable applies the cover licence classes (LKP-150): Discogs images
// are never shown to visitors (a placeholder instead), cached covers only
// while they may be kept, and DNB covers are never stored at all.
func coverShareable(source, expires string, now time.Time) bool {
	if catalog.LicenceOf(source).Class == "cached-no-share" {
		return false
	}
	if expires != "" {
		t, err := time.Parse(time.RFC3339Nano, expires)
		if err != nil || !t.After(now) {
			return false
		}
	}
	return true
}

// Includes decides whether an item with these copy statuses is on a library
// share, and whether it shows as "currently lent" (design 06 defaults).
func Includes(o Options, media string, statuses []string) (include, lent bool) {
	if len(o.Media) > 0 && !slices.Contains(o.Media, media) {
		return false, false
	}
	has := func(s string) bool { return slices.Contains(statuses, s) }
	switch {
	case has(catalog.StatusInLibrary):
		return true, false
	case has(catalog.StatusLentOut):
		return o.Lent == "show", true
	case has(catalog.StatusBorrowed):
		return o.Borrowed, false
	case has(catalog.StatusFormer):
		return o.Former, false
	}
	return false, false
}

// CoverAt returns the stored cover path at position n (1-based) of the list
// last built for a share; the list is rebuilt when it is older than a minute
// or missing, so covers follow the JSON the visitor loaded.
func (s *Service) CoverAt(ctx context.Context, l Link, n int) (string, bool) {
	s.mu.Lock()
	c, ok := s.lists[l.ID]
	s.mu.Unlock()
	if !ok || s.Clock.Now().Sub(c.at) > 10*time.Minute {
		if _, err := s.Build(ctx, l); err != nil {
			return "", false
		}
		s.mu.Lock()
		c = s.lists[l.ID]
		s.mu.Unlock()
	}
	if n < 1 || n > len(c.covers) {
		return "", false
	}
	return c.covers[n-1], true
}

// ClearTx revokes every shared list by deleting it ("Clear all data",
// EXP-130); the saved presentation defaults stay.
func (s *Service) ClearTx(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM share_link`)
	return err
}
