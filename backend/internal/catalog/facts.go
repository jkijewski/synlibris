package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// This file is what other modules may ask of the catalogue without
// identity checks of their own (they did those before): the catalogue owns
// its tables (catalog_*, reading_mark), and no other module reads or writes
// them (design 12, ADR 0005, TestModulesOwnTheirTables).

// placeholders returns "?,?,…" and the arguments for an IN list.
func placeholders(vals []string) (string, []any) {
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(vals)), ","), args
}

// CountLive counts the items in the library (not deleted).
func (s *Service) CountLive(ctx context.Context) (int, error) {
	var n int
	err := s.DB.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_item WHERE deleted_at IS NULL`).Scan(&n)
	return n, err
}

// LiveIDs lists the items in the library, in title order.
func (s *Service) LiveIDs(ctx context.Context) ([]string, error) {
	rows, err := s.DB.R.QueryContext(ctx, `SELECT id FROM catalog_item WHERE deleted_at IS NULL ORDER BY title_sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// IsLive tells whether an item exists and is not deleted.
func (s *Service) IsLive(ctx context.Context, id string) (bool, error) {
	return isLive(ctx, s.DB.R, id)
}

// IsLiveTx is IsLive inside the caller's transaction.
func (s *Service) IsLiveTx(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	return isLive(ctx, tx, id)
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func isLive(ctx context.Context, q queryer, id string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_item WHERE id=? AND deleted_at IS NULL`, id).Scan(&n)
	return n > 0, err
}

// Brief is what lists of other modules show about an item.
type Brief struct {
	ID            string
	Title         string
	Deleted       bool
	HasCover      bool
	ImportProblem string // extra.import_problem: "mistyped", "unreadable" … (IMP-080)
}

// Briefs returns the items among ids that exist (deleted ones too).
func (s *Service) Briefs(ctx context.Context, ids []string) (map[string]Brief, error) {
	out := map[string]Brief{}
	for len(ids) > 0 {
		chunk := ids[:min(len(ids), 500)] // SQLite's variable limit
		ids = ids[len(chunk):]
		ph, args := placeholders(chunk)
		rows, err := s.DB.R.QueryContext(ctx, `SELECT id, title, deleted_at IS NOT NULL, COALESCE(cover_path,'')<>'', COALESCE(json_extract(extra,'$.import_problem'),'')
			FROM catalog_item WHERE id IN (`+ph+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var b Brief
			if err := rows.Scan(&b.ID, &b.Title, &b.Deleted, &b.HasCover, &b.ImportProblem); err != nil {
				rows.Close()
				return nil, err
			}
			out[b.ID] = b
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// LiveByCode finds an item in the library with one of the code forms (an
// ISBN-10 and its ISBN-13, say); ok is false when there is none.
func (s *Service) LiveByCode(ctx context.Context, forms []string) (id, title string, ok bool, err error) {
	if len(forms) == 0 {
		return "", "", false, nil
	}
	ph, args := placeholders(forms)
	err = s.DB.R.QueryRowContext(ctx, `SELECT i.id, i.title FROM catalog_identifier ci JOIN catalog_item i ON i.id=ci.item_id
		WHERE i.deleted_at IS NULL AND ci.value IN (`+ph+`) LIMIT 1`, args...).Scan(&id, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return id, title, err == nil, err
}

// DropCopyTx removes a copy added by mistake (an import undone); a copy
// already removed stays as it is.
func (s *Service) DropCopyTx(ctx context.Context, tx *sql.Tx, copyID string, now time.Time) error {
	ts := storage.Now(now)
	_, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL`, ts, ts, copyID)
	return err
}

// FirstIdentifier returns the item's first code of the kinds given, in
// that order of preference ("" when it has none).
func (s *Service) FirstIdentifier(ctx context.Context, itemID string, kinds ...string) (string, error) {
	for _, k := range kinds {
		var v string
		err := s.DB.R.QueryRowContext(ctx, `SELECT value FROM catalog_identifier WHERE item_id=? AND kind=? LIMIT 1`, itemID, k).Scan(&v)
		if err == nil {
			return v, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	return "", nil
}

// Missing covers (the owner's "Fetch missing covers" run, LKP-160).

// SmallCover: a stored cover whose long side is below this many pixels is
// small (a source's preview picture); cover runs look for a bigger one.
const SmallCover = 400

// NoCoverFilter chooses items without a cover or with a small one.
type NoCoverFilter struct {
	MediaType     string    // "" = all
	AddedAfter    string    // YYYY-MM-DD, "" = no limit
	AddedBefore   string    // YYYY-MM-DD, "" = no limit
	CheckedBefore time.Time // zero = also items checked recently
}

func (f NoCoverFilter) where() (string, []any) {
	q := `deleted_at IS NULL AND (cover_path IS NULL OR cover_path='' OR (cover_px > 0 AND cover_px < ` + strconv.Itoa(SmallCover) + ` AND COALESCE(cover_source,'') <> 'own_photo'))`
	var args []any
	if f.MediaType != "" {
		q += ` AND media_type=?`
		args = append(args, f.MediaType)
	}
	if f.AddedAfter != "" {
		q += ` AND created_at >= ?`
		args = append(args, f.AddedAfter)
	}
	if f.AddedBefore != "" {
		q += ` AND created_at < ?`
		args = append(args, f.AddedBefore+"T99")
	}
	if !f.CheckedBefore.IsZero() {
		q += ` AND (cover_checked_at IS NULL OR cover_checked_at < ?)`
		args = append(args, storage.Now(f.CheckedBefore))
	}
	return q, args
}

// CountNoCover counts the items the filter chooses.
func (s *Service) CountNoCover(ctx context.Context, f NoCoverFilter) (int, error) {
	where, args := f.where()
	var n int
	err := s.DB.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_item WHERE `+where, args...).Scan(&n)
	return n, err
}

// NextNoCover returns the next item the filter chooses after the id
// afterID, in id order; ok is false when there is none.
func (s *Service) NextNoCover(ctx context.Context, f NoCoverFilter, afterID string) (id string, ok bool, err error) {
	where, args := f.where()
	err = s.DB.R.QueryRowContext(ctx, `SELECT id FROM catalog_item WHERE `+where+` AND id > ? ORDER BY id LIMIT 1`, append(args, afterID)...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// UnmeasuredCovers lists up to limit items with a stored cover whose size
// is not known yet.
func (s *Service) UnmeasuredCovers(ctx context.Context, limit int) (map[string]string, error) {
	rs, err := s.DB.R.QueryContext(ctx, `SELECT id, cover_path FROM catalog_item WHERE cover_path IS NOT NULL AND cover_path<>'' AND cover_px IS NULL LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[string]string{}
	for rs.Next() {
		var id, p string
		if err := rs.Scan(&id, &p); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rs.Err()
}

// SetCoverPx records the long side of an item's stored cover, if path is
// still its cover; 0 for a file that could not be read.
func (s *Service) SetCoverPx(ctx context.Context, itemID, path string, px int) error {
	_, err := s.DB.W.ExecContext(ctx, `UPDATE catalog_item SET cover_px=? WHERE id=? AND cover_path=?`, px, itemID, path)
	return err
}

// CoverState is what a cover run needs to know about an item: its cover,
// and for sources that complete a candidate (TMDB, fanart.tv, TheAudioDB)
// its title, year, language and stored identifiers.
type CoverState struct {
	MediaType     string
	CoverPath     string
	CoverPx       int // long side of the stored cover, 0 = unknown
	CoverSource   string
	SourcesTried  string // JSON {source: last try}
	Title         string
	OriginalTitle string
	Year          int
	Language      string
	Identifiers   map[string]string // kind -> first value
}

// CoverStateOf returns an item's cover state.
func (s *Service) CoverStateOf(ctx context.Context, itemID string) (CoverState, error) {
	var c CoverState
	err := s.DB.R.QueryRowContext(ctx, `SELECT media_type, COALESCE(cover_path,''), COALESCE(cover_px,0), COALESCE(cover_source,''), COALESCE(cover_sources_tried,'{}'), title, COALESCE(original_title,''),
		COALESCE(published_year,0), COALESCE(language,'') FROM catalog_item WHERE id=?`, itemID).
		Scan(&c.MediaType, &c.CoverPath, &c.CoverPx, &c.CoverSource, &c.SourcesTried, &c.Title, &c.OriginalTitle, &c.Year, &c.Language)
	if err != nil {
		return c, err
	}
	c.Identifiers = map[string]string{}
	rs, err := s.DB.R.QueryContext(ctx, `SELECT kind, value FROM catalog_identifier WHERE item_id=? ORDER BY kind, value`, itemID)
	if err != nil {
		return c, err
	}
	defer rs.Close()
	for rs.Next() {
		var k, v string
		if err := rs.Scan(&k, &v); err != nil {
			return c, err
		}
		if c.Identifiers[k] == "" {
			c.Identifiers[k] = v
		}
	}
	return c, rs.Err()
}

// SetCoverTried records which cover sources were tried; a non-zero checked
// also records when the item was last checked for a cover.
func (s *Service) SetCoverTried(ctx context.Context, itemID, sourcesTried string, checked time.Time) error {
	if checked.IsZero() {
		_, err := s.DB.W.ExecContext(ctx, `UPDATE catalog_item SET cover_sources_tried=? WHERE id=?`, sourcesTried, itemID)
		return err
	}
	_, err := s.DB.W.ExecContext(ctx, `UPDATE catalog_item SET cover_sources_tried=?, cover_checked_at=? WHERE id=?`, sourcesTried, storage.Now(checked), itemID)
	return err
}

// Shared lists (SHARE-*).

// Shareable is an item as a shared list may show it.
type Shareable struct {
	MediaType, Title, Subtitle, Publisher, Format string
	Year                                          int
	CoverPath, CoverSource, CoverExpiresAt        string
	People                                        string   // the first three, comma-separated
	Statuses                                      []string // of the copies in the library's records
}

// Shareables lists the items a shared list may include, in title order:
// never-expose and deleted items are left out here and cannot be included
// by any option (SHARE-050).
func (s *Service) Shareables(ctx context.Context) ([]Shareable, error) {
	rows, err := s.DB.R.QueryContext(ctx, `SELECT i.media_type, i.title, COALESCE(i.subtitle,''), COALESCE(i.published_year,0), COALESCE(i.publisher,''), COALESCE(i.format_detail,''),
		COALESCE(i.cover_path,''), COALESCE(i.cover_source,''), COALESCE(i.cover_expires_at,''),
		COALESCE((SELECT group_concat(name, ', ') FROM (SELECT p.name FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id WHERE c.item_id=i.id ORDER BY c.position LIMIT 3)),''),
		COALESCE((SELECT group_concat(status) FROM catalog_copy c WHERE c.item_id=i.id AND c.deleted_at IS NULL),'')
		FROM catalog_item i WHERE i.deleted_at IS NULL AND i.never_expose = 0
		ORDER BY i.title_sort, i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Shareable
	for rows.Next() {
		var x Shareable
		var statuses string
		if err := rows.Scan(&x.MediaType, &x.Title, &x.Subtitle, &x.Year, &x.Publisher, &x.Format, &x.CoverPath, &x.CoverSource, &x.CoverExpiresAt,
			&x.People, &statuses); err != nil {
			return nil, err
		}
		x.Statuses = strings.Split(statuses, ",")
		out = append(out, x)
	}
	return out, rows.Err()
}
