// Package wish is the wishlist module (WISH-010, WISH-040, WISH-050, design
// 06): each person's own, private list of specific items they want, added by
// scanning or from a catalogue search. Nobody else sees it, the owner
// included, until its owner shares it as a whole (SHARE-010). When the
// person adds the item to the library, their entry closes (family-wide
// switch: remove, ask, keep); other people's entries only say "now in the
// library". Changes are not written to the family history, so a wish stays
// private.
//
// The module owns wish_entry and wish_code.
package wish

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/settings"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Closed reasons.
const (
	Got     = "got"     // the person has it (added to the library, or not)
	Removed = "removed" // taken off the list
)

// Enqueuer queues the cover download of a new entry.
type Enqueuer interface {
	EnqueueTx(ctx context.Context, tx *sql.Tx, kind string, payload any) error
}

// CoverJob is the job that downloads an entry's cover.
const CoverJob = "wish_cover"

// Service implements the use cases.
type Service struct {
	DB       *storage.DB
	Clock    platform.Clock
	Catalog  *catalog.Service
	Settings *settings.Store
	Jobs     Enqueuer // may be nil in tests
}

// Entry is one wish as its owner sees it.
type Entry struct {
	ID           string   `json:"id"`
	MediaType    string   `json:"media_type"`
	Title        string   `json:"title"`
	People       string   `json:"people,omitempty"`
	Publisher    string   `json:"publisher,omitempty"`
	Year         int      `json:"year,omitempty"`
	Edition      string   `json:"edition,omitempty"`
	Format       string   `json:"format,omitempty"`
	Codes        []string `json:"codes"`
	Priority     int      `json:"priority"`
	Note         string   `json:"note,omitempty"`
	WhereSeen    string   `json:"where_seen,omitempty"`
	Price        string   `json:"price,omitempty"`
	HasCover     bool     `json:"has_cover"`
	InLibrary    bool     `json:"in_library"` // the family has this edition now (WISH-050)
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
	Version      int      `json:"version"`
	ClosedAt     string   `json:"closed_at,omitempty"`
	ClosedReason string   `json:"closed_reason,omitempty"`
	ClosedItemID string   `json:"closed_item_id,omitempty"`

	coverPath string
}

// Input adds an entry: the catalogue record as the scan or search found it
// (the same shape as a new item), and the wish's own fields.
type Input struct {
	Item      catalog.ItemInput `json:"item"`
	Priority  int               `json:"priority"`
	Note      string            `json:"note"`
	WhereSeen string            `json:"where_seen"`
	Price     string            `json:"price"`
}

// Patch changes the wish's own fields; nil = unchanged.
type Patch struct {
	Priority  *int    `json:"priority"`
	Note      *string `json:"note"`
	WhereSeen *string `json:"where_seen"`
	Price     *string `json:"price"`
}

const tsLayout = "2006-01-02T15:04:05Z"

func ts(t time.Time) string { return t.UTC().Format(tsLayout) }

func clean(v string, max int) string {
	v = strings.TrimSpace(v)
	if utf8.RuneCountInString(v) > max {
		v = string([]rune(v)[:max])
	}
	return v
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func editor(a identity.Actor) error {
	if !a.CanEdit() {
		return platform.Forbidden("Only the owner and family members have a wishlist.")
	}
	return nil
}

func checkPriority(p int) error {
	if p < 1 || p > 3 {
		return platform.Invalid("bad_priority", "Priority is 1, 2 or 3 stars.")
	}
	return nil
}

// people returns the first three main people and their folded forms.
func people(cs []catalog.Contributor) (string, string) {
	var names, folded []string
	for _, c := range cs {
		n := strings.TrimSpace(c.Name)
		if n == "" {
			continue
		}
		if len(names) < 3 {
			names = append(names, n)
		}
		folded = append(folded, platform.Fold(n))
	}
	if len(folded) == 0 {
		return "", ""
	}
	return strings.Join(names, ", "), "|" + strings.Join(folded, "|") + "|"
}

// Add puts a specific item on the person's own wishlist (WISH-010). The same
// edition twice is refused.
func (s *Service) Add(ctx context.Context, a identity.Actor, in Input) (*Entry, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	it := in.Item
	it.Title = clean(it.Title, 500)
	if it.Title == "" {
		return nil, platform.Invalid("title_required", "A wish needs a title.")
	}
	if it.MediaType == "" {
		it.MediaType = "book"
	}
	if !mediatype.Valid(it.MediaType) {
		return nil, platform.Invalid("bad_media", "Unknown media type: "+it.MediaType)
	}
	if in.Priority == 0 {
		in.Priority = 2
	}
	if err := checkPriority(in.Priority); err != nil {
		return nil, err
	}
	codes := catalog.CodeForms(it.Identifiers)
	if len(codes) > 0 {
		if e, err := s.openByCodes(ctx, a.UserID, codes); err != nil {
			return nil, err
		} else if e != "" {
			return nil, &platform.Error{Kind: platform.ErrConflict, Code: "already_wished", Message: "This is already on your wishlist."}
		}
	}
	coverURLs := it.CoverURLs
	if len(coverURLs) > 10 {
		coverURLs = coverURLs[:10]
	}
	it.Copy = nil
	rec, _ := json.Marshal(it)
	pp, pf := people(it.Contributors)
	now := s.Clock.Now()
	id := platform.NewID()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO wish_entry (id, user_id, media_type, title, title_folded, people, people_folded, publisher, year, edition, format,
		record, priority, note, where_seen, price, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, a.UserID, it.MediaType, it.Title, platform.Fold(it.Title), pp, pf, nz(clean(it.Publisher, 300)), it.PublishedYear,
		nz(clean(it.Edition, 200)), nz(clean(it.FormatDetail, 200)), string(rec), in.Priority, nz(clean(in.Note, 500)),
		nz(clean(in.WhereSeen, 300)), nz(clean(in.Price, 50)), ts(now), ts(now)); err != nil {
		return nil, err
	}
	for _, c := range codes {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO wish_code VALUES (?,?)`, id, c); err != nil {
			return nil, err
		}
	}
	if len(coverURLs) > 0 && s.Jobs != nil {
		if err := s.Jobs.EnqueueTx(ctx, tx, CoverJob, map[string]any{"entry_id": id, "urls": coverURLs}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

func (s *Service) openByCodes(ctx context.Context, userID string, codes []string) (string, error) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")
	args := []any{userID}
	for _, c := range codes {
		args = append(args, c)
	}
	var id string
	err := s.DB.R.QueryRowContext(ctx, `SELECT e.id FROM wish_entry e JOIN wish_code w ON w.entry_id=e.id
		WHERE e.user_id=? AND e.closed_at IS NULL AND w.code IN (`+ph+`) LIMIT 1`, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

const entryCols = `id, media_type, title, people, COALESCE(publisher,''), COALESCE(year,0), COALESCE(edition,''), COALESCE(format,''),
	priority, COALESCE(note,''), COALESCE(where_seen,''), COALESCE(price,''), COALESCE(cover_path,''), created_at, updated_at, version,
	COALESCE(closed_at,''), COALESCE(closed_reason,''), COALESCE(closed_item_id,'')`

type scanner interface{ Scan(dest ...any) error }

func scanEntry(r scanner) (*Entry, error) {
	var e Entry
	err := r.Scan(&e.ID, &e.MediaType, &e.Title, &e.People, &e.Publisher, &e.Year, &e.Edition, &e.Format, &e.Priority, &e.Note, &e.WhereSeen,
		&e.Price, &e.coverPath, &e.CreatedAt, &e.UpdatedAt, &e.Version, &e.ClosedAt, &e.ClosedReason, &e.ClosedItemID)
	if err != nil {
		return nil, err
	}
	e.HasCover = e.coverPath != ""
	e.Codes = []string{}
	return &e, nil
}

// Get returns one of the person's own entries; other people's are "not found".
func (s *Service) Get(ctx context.Context, a identity.Actor, id string) (*Entry, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	e, err := scanEntry(s.DB.R.QueryRowContext(ctx, `SELECT `+entryCols+` FROM wish_entry WHERE id=? AND user_id=?`, id, a.UserID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, platform.NotFound("No such wish.")
	}
	if err != nil {
		return nil, err
	}
	if err := s.fill(ctx, []*Entry{e}); err != nil {
		return nil, err
	}
	return e, nil
}

// fill adds codes and "now in the library" to entries.
func (s *Service) fill(ctx context.Context, es []*Entry) error {
	if len(es) == 0 {
		return nil
	}
	byID := map[string]*Entry{}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(es)), ",")
	args := make([]any, len(es))
	for i, e := range es {
		byID[e.ID] = e
		args[i] = e.ID
	}
	rows, err := s.DB.R.QueryContext(ctx, `SELECT entry_id, code FROM wish_code WHERE entry_id IN (`+ph+`) ORDER BY code`, args...)
	if err != nil {
		return err
	}
	var all []string
	for rows.Next() {
		var id, c string
		if err := rows.Scan(&id, &c); err != nil {
			rows.Close()
			return err
		}
		byID[id].Codes = append(byID[id].Codes, c)
		all = append(all, c)
	}
	rows.Close()
	have, err := s.Catalog.HaveCodes(ctx, all)
	if err != nil {
		return err
	}
	for _, e := range es {
		for _, c := range e.Codes {
			if have[c] {
				e.InLibrary = true
			}
		}
	}
	return nil
}

// List returns the person's own wishlist: open entries by priority (★★★
// first) and newest, or the closed ones (got or removed), newest first.
func (s *Service) List(ctx context.Context, a identity.Actor, closed bool) ([]*Entry, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	q := `SELECT ` + entryCols + ` FROM wish_entry WHERE user_id=? AND closed_at IS NULL ORDER BY priority DESC, created_at DESC, id`
	if closed {
		q = `SELECT ` + entryCols + ` FROM wish_entry WHERE user_id=? AND closed_at IS NOT NULL ORDER BY closed_at DESC, id LIMIT 200`
	}
	rows, err := s.DB.R.QueryContext(ctx, q, a.UserID)
	if err != nil {
		return nil, err
	}
	out := []*Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.fill(ctx, out)
}

// Update changes priority, note, where seen and price.
func (s *Service) Update(ctx context.Context, a identity.Actor, id string, p Patch) (*Entry, error) {
	e, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if p.Priority != nil {
		if err := checkPriority(*p.Priority); err != nil {
			return nil, err
		}
		e.Priority = *p.Priority
	}
	if p.Note != nil {
		e.Note = clean(*p.Note, 500)
	}
	if p.WhereSeen != nil {
		e.WhereSeen = clean(*p.WhereSeen, 300)
	}
	if p.Price != nil {
		e.Price = clean(*p.Price, 50)
	}
	if _, err := s.DB.W.ExecContext(ctx, `UPDATE wish_entry SET priority=?, note=?, where_seen=?, price=?, updated_at=?, version=version+1 WHERE id=? AND user_id=?`,
		e.Priority, nz(e.Note), nz(e.WhereSeen), nz(e.Price), ts(s.Clock.Now()), id, a.UserID); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

// Close takes an entry off the list: got it (whether or not it joins the
// library) or removed. It stays in the closed list and can come back.
func (s *Service) Close(ctx context.Context, a identity.Actor, id, reason string) (*Entry, error) {
	if reason != Got && reason != Removed {
		return nil, platform.Invalid("bad_reason", "Close a wish as got or removed.")
	}
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	now := ts(s.Clock.Now())
	if _, err := s.DB.W.ExecContext(ctx, `UPDATE wish_entry SET closed_at=?, closed_reason=?, closed_by=?, updated_at=?, version=version+1
		WHERE id=? AND user_id=? AND closed_at IS NULL`, now, reason, a.UserID, now, id, a.UserID); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

// Restore puts a closed entry back on the list with one tap (WISH-040).
func (s *Service) Restore(ctx context.Context, a identity.Actor, id string) (*Entry, error) {
	e, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if e.ClosedAt == "" {
		return e, nil
	}
	if len(e.Codes) > 0 {
		if other, err := s.openByCodes(ctx, a.UserID, e.Codes); err != nil {
			return nil, err
		} else if other != "" {
			return nil, &platform.Error{Kind: platform.ErrConflict, Code: "already_wished", Message: "This is already on your wishlist."}
		}
	}
	if _, err := s.DB.W.ExecContext(ctx, `UPDATE wish_entry SET closed_at=NULL, closed_reason=NULL, closed_item_id=NULL, closed_by=NULL, updated_at=?, version=version+1
		WHERE id=? AND user_id=?`, ts(s.Clock.Now()), id, a.UserID); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

// Record returns the catalogue record of an entry, to add it to the library.
func (s *Service) Record(ctx context.Context, a identity.Actor, id string) (catalog.ItemInput, error) {
	var in catalog.ItemInput
	if err := editor(a); err != nil {
		return in, err
	}
	var raw string
	err := s.DB.R.QueryRowContext(ctx, `SELECT record FROM wish_entry WHERE id=? AND user_id=?`, id, a.UserID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return in, platform.NotFound("No such wish.")
	}
	if err != nil {
		return in, err
	}
	err = json.Unmarshal([]byte(raw), &in)
	return in, err
}

// MarkGot closes an open entry as got by the given library item (after
// "Add to library" from the wishlist, whatever the family-wide switch says).
func (s *Service) MarkGot(ctx context.Context, a identity.Actor, id, itemID string) error {
	now := ts(s.Clock.Now())
	_, err := s.DB.W.ExecContext(ctx, `UPDATE wish_entry SET closed_at=?, closed_reason='got', closed_item_id=?, closed_by=?, updated_at=?, version=version+1
		WHERE id=? AND user_id=? AND closed_at IS NULL`, now, itemID, a.UserID, now, id, a.UserID)
	return err
}

// ---- adding to the library (WISH-040)

// CopyAdded runs inside the catalogue's transaction when a copy joins the
// library. With "remove automatically", the adder's OWN open entries with
// the same code close as got (only the adder's list;
// other people's entries just show "now in the library"). A match by title
// and people only never closes anything; the app asks.
func (s *Service) CopyAdded(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, itemID string) error {
	if a.UserID == "" || s.onAdd(ctx) != "remove" {
		return nil
	}
	k, err := s.Catalog.MatchKeysTx(ctx, tx, itemID)
	if err != nil || len(k.Codes) == 0 {
		return err
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(k.Codes)), ",")
	args := []any{ts(now), itemID, a.UserID, ts(now), a.UserID}
	for _, c := range k.Codes {
		args = append(args, c)
	}
	_, err = tx.ExecContext(ctx, `UPDATE wish_entry SET closed_at=?, closed_reason='got', closed_item_id=?, closed_by=?, updated_at=?, version=version+1
		WHERE user_id=? AND closed_at IS NULL AND id IN (SELECT entry_id FROM wish_code WHERE code IN (`+ph+`))`, args...)
	return err
}

func (s *Service) onAdd(ctx context.Context) string {
	v, err := s.Settings.Get(ctx, "wishlist")
	if err != nil {
		return "remove"
	}
	if w, ok := v.(*settings.Wishlist); ok && w.OnAdd != "" {
		return w.OnAdd
	}
	return "remove"
}

// AfterAdd tells the app, after the person added an item or a copy, what
// happened to their own wishlist: entries that just closed (with an undo),
// and entries to ask about ("This is on your wishlist. Remove it?"): the
// same code with "ask", and the same title and people with "remove" or
// "ask". With "keep" nothing is asked.
type AfterAdd struct {
	OnAdd  string   `json:"on_add"`
	Closed []*Entry `json:"closed"`
	Ask    []*Entry `json:"ask"`
}

// After returns the person's wishlist matches of an item they just added.
func (s *Service) After(ctx context.Context, a identity.Actor, itemID string) (*AfterAdd, error) {
	if !a.CanEdit() {
		return nil, nil
	}
	mode := s.onAdd(ctx)
	out := &AfterAdd{OnAdd: mode, Closed: []*Entry{}, Ask: []*Entry{}}
	since := ts(s.Clock.Now().Add(-2 * time.Minute))
	rows, err := s.DB.R.QueryContext(ctx, `SELECT `+entryCols+` FROM wish_entry WHERE user_id=? AND closed_item_id=? AND closed_reason='got' AND closed_at >= ?`,
		a.UserID, itemID, since)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out.Closed = append(out.Closed, e)
	}
	rows.Close()
	if mode != "keep" {
		k, err := s.Catalog.MatchKeys(ctx, itemID)
		if err != nil {
			return nil, err
		}
		open, err := s.List(ctx, a, false)
		if err != nil {
			return nil, err
		}
		for _, e := range open {
			same := false
			for _, c := range e.Codes {
				if slices.Contains(k.Codes, c) {
					same = true
				}
			}
			if same && mode == "ask" || !same && s.sameWork(ctx, e.ID, k) {
				out.Ask = append(out.Ask, e)
			}
		}
	}
	if err := s.fill(ctx, out.Closed); err != nil {
		return nil, err
	}
	if len(out.Closed) == 0 && len(out.Ask) == 0 {
		return nil, nil
	}
	return out, nil
}

// sameWork: the same folded title, and a person in common when both have people.
func (s *Service) sameWork(ctx context.Context, id string, k catalog.MatchKeys) bool {
	var title, pf string
	if err := s.DB.R.QueryRowContext(ctx, `SELECT title_folded, people_folded FROM wish_entry WHERE id=?`, id).Scan(&title, &pf); err != nil {
		return false
	}
	if title == "" || title != k.Title {
		return false
	}
	if pf == "" || len(k.People) == 0 {
		return true
	}
	for _, p := range k.People {
		if strings.Contains(pf, "|"+p+"|") {
			return true
		}
	}
	return false
}

// ---- covers

// CoverPath returns the stored cover of one of the person's own entries.
func (s *Service) CoverPath(ctx context.Context, a identity.Actor, id string) (string, error) {
	var p string
	err := s.DB.R.QueryRowContext(ctx, `SELECT COALESCE(cover_path,'') FROM wish_entry WHERE id=? AND user_id=?`, id, a.UserID).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) || p == "" {
		return "", platform.NotFound("No cover.")
	}
	return p, err
}

// HasCover reports whether an entry already has a cover (the job skips it).
func (s *Service) HasCover(ctx context.Context, id string) (bool, error) {
	var p string
	err := s.DB.R.QueryRowContext(ctx, `SELECT COALESCE(cover_path,'') FROM wish_entry WHERE id=?`, id).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil // gone: nothing to do
	}
	return p != "", err
}

// SetCover stores a downloaded cover with the image address it came from,
// when, and its source's licence class and note at that moment (LKP-150).
func (s *Service) SetCover(ctx context.Context, id, path, source, originURL string) error {
	l := catalog.LicenceOf(source)
	_, err := s.DB.W.ExecContext(ctx, `UPDATE wish_entry SET cover_path=?, cover_source=?, cover_origin_url=?, cover_fetched_at=?, cover_licence_class=?, cover_licence_note=?
		WHERE id=? AND cover_path IS NULL`, path, source, originURL, storage.Now(s.Clock.Now()), l.Class, l.Note, id)
	return err
}

// ---- shared wishlist (SHARE-050)

// Shared is an open entry as a shared wishlist may show it.
type Shared struct {
	MediaType, Title, People, Publisher, Edition, Format, Note, Code string
	Year, Priority                                                   int
	CoverPath                                                        string
}

// Shareables lists a person's open entries for their shared wishlist, by
// priority. Where seen, price and dates never leave the NAS.
func (s *Service) Shareables(ctx context.Context, userID string) ([]Shared, error) {
	es, err := s.List(ctx, identity.Actor{UserID: userID, Role: identity.RoleMember}, false)
	if err != nil {
		return nil, err
	}
	out := make([]Shared, 0, len(es))
	for _, e := range es {
		x := Shared{MediaType: e.MediaType, Title: e.Title, People: e.People, Publisher: e.Publisher, Edition: e.Edition, Format: e.Format,
			Note: e.Note, Year: e.Year, Priority: e.Priority, CoverPath: e.coverPath}
		x.Code = preferredCode(e.Codes)
		out = append(out, x)
	}
	return out, nil
}

// preferredCode picks the code a giver searches for: an ISBN (978/979)
// first, then any EAN, then a UPC.
func preferredCode(cs []string) string {
	for _, c := range cs {
		if len(c) == 13 && (strings.HasPrefix(c, "978") || strings.HasPrefix(c, "979")) {
			return c
		}
	}
	for _, c := range cs {
		if len(c) == 13 {
			return c
		}
	}
	if len(cs) > 0 {
		return cs[0]
	}
	return ""
}
