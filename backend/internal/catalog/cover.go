package catalog

import (
	"context"
	"database/sql"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// SetCover records a stored cover file for an item.
func (s *Service) SetCover(ctx context.Context, a identity.Actor, itemID, path, source string) error {
	return s.SetCoverFrom(ctx, a, itemID, path, source, "", "")
}

// SetCoverFrom records a stored cover with the link to its source record and
// the image address it was downloaded from (originURL, kept with its licence
// note: LKP-150).
func (s *Service) SetCoverFrom(ctx context.Context, a identity.Actor, itemID, path, source, sourceURL, originURL string) error {
	return s.setCover(ctx, a, itemID, path, source, sourceURL, originURL, "", time.Time{})
}

// SetCoverCached records a cover that may only be kept as a cache (Google
// Books, Discogs: LKP-130): it is refreshed from imageURL or deleted after
// until (RefreshCached in the covers module).
func (s *Service) SetCoverCached(ctx context.Context, a identity.Actor, itemID, path, source, sourceURL, imageURL string, until time.Time) error {
	return s.setCover(ctx, a, itemID, path, source, sourceURL, imageURL, imageURL, until)
}

// setCover stores a cover with where it came from and the licence class and
// note of its source at this moment (LKP-150): a later change of a source's
// terms does not rewrite what applied when the cover was taken.
func (s *Service) setCover(ctx context.Context, a identity.Actor, itemID, path, source, sourceURL, originURL, imageURL string, until time.Time) error {
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(cover_source,'') FROM catalog_item WHERE id=?`, itemID).Scan(&old); err != nil {
		return platform.NotFound("No such item.")
	}
	var exp any
	if imageURL != "" {
		exp = storage.Now(until)
	}
	l := LicenceOf(source)
	if _, err := tx.ExecContext(ctx, `UPDATE catalog_item SET cover_path=?, cover_px=NULL, cover_source=?, cover_source_url=?, cover_image_url=?, cover_expires_at=?, cover_checked_at=NULL,
		cover_origin_url=?, cover_fetched_at=?, cover_licence_class=?, cover_licence_note=?, version=version+1, updated_at=? WHERE id=?`,
		path, source, nz(sourceURL), nz(imageURL), exp, nz(originURL), storage.Now(now), l.Class, l.Note, storage.Now(now), itemID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO catalog_field_source VALUES (?, 'cover', ?, ?)`, itemID, source, storage.Now(now)); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, now, a, "item", itemID, itemID, "cover", map[string]any{"cover_source": old}, map[string]any{"cover_source": source}); err != nil {
		return err
	}
	return tx.Commit()
}

// CachedCover is a cached cover due for refresh (LKP-130).
type CachedCover struct {
	ItemID   string
	Path     string // "" when the file was already deleted (refresh failed)
	Source   string
	ImageURL string
}

// ExpiredCovers lists cached covers whose time is up.
func (s *Service) ExpiredCovers(ctx context.Context, limit int) ([]CachedCover, error) {
	rs, err := s.DB.R.QueryContext(ctx, `SELECT id, COALESCE(cover_path,''), COALESCE(cover_source,''), cover_image_url FROM catalog_item
		WHERE cover_expires_at IS NOT NULL AND cover_expires_at <= ? AND cover_image_url IS NOT NULL ORDER BY cover_expires_at LIMIT ?`, storage.Now(s.Clock.Now()), limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []CachedCover
	for rs.Next() {
		var c CachedCover
		if err := rs.Scan(&c.ItemID, &c.Path, &c.Source, &c.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rs.Err()
}

// RenewCover replaces a cached cover's file with a fresh copy; it is a cache
// refresh, not an edit, so the item's version and history stay. It does
// nothing when the cover changed meanwhile (oldPath no longer current).
func (s *Service) RenewCover(ctx context.Context, itemID, oldPath, path string, until time.Time) (bool, error) {
	r, err := s.DB.W.ExecContext(ctx, `UPDATE catalog_item SET cover_path=?, cover_px=NULL, cover_expires_at=?, cover_fetched_at=? WHERE id=? AND COALESCE(cover_path,'')=? AND cover_image_url IS NOT NULL`,
		path, storage.Now(until), storage.Now(s.Clock.Now()), itemID, oldPath)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}

// DropCover removes a cached cover whose time is up. With retryAt set the
// source is asked again then (it did not answer); otherwise the cover is
// gone at the source and the item is back to "no cover" (LKP-130).
func (s *Service) DropCover(ctx context.Context, itemID, oldPath string, retryAt time.Time) error {
	now := storage.Now(s.Clock.Now())
	if !retryAt.IsZero() {
		_, err := s.DB.W.ExecContext(ctx, `UPDATE catalog_item SET cover_path=NULL, cover_px=NULL, cover_expires_at=?, version=version+1, updated_at=? WHERE id=? AND COALESCE(cover_path,'')=? AND cover_image_url IS NOT NULL`,
			storage.Now(retryAt), now, itemID, oldPath)
		return err
	}
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `UPDATE catalog_item SET cover_path=NULL, cover_px=NULL, cover_source=NULL, cover_source_url=NULL, cover_image_url=NULL, cover_expires_at=NULL,
		cover_origin_url=NULL, cover_fetched_at=NULL, cover_licence_class=NULL, cover_licence_note=NULL, version=version+1, updated_at=?
		WHERE id=? AND COALESCE(cover_path,'')=? AND cover_image_url IS NOT NULL`, now, itemID, oldPath)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_field_source WHERE item_id=? AND field='cover'`, itemID); err != nil {
		return err
	}
	return tx.Commit()
}

// CoverPath returns the stored cover path of a visible item.
func (s *Service) CoverPath(ctx context.Context, a identity.Actor, itemID string) (string, error) {
	p, _, err := s.CoverFile(ctx, a, itemID)
	return p, err
}

// CoverFile returns the stored cover path of a visible item and, for a
// cached cover, until when it may be kept; a cached cover past that time is
// not served while it waits for its refresh (LKP-130).
func (s *Service) CoverFile(ctx context.Context, a identity.Actor, itemID string) (string, time.Time, error) {
	var p string
	var deleted, exp sql.NullString
	err := s.DB.R.QueryRowContext(ctx, `SELECT COALESCE(cover_path,''), deleted_at, cover_expires_at FROM catalog_item WHERE id=?`, itemID).Scan(&p, &deleted, &exp)
	if err != nil || p == "" || (deleted.Valid && !a.IsOwner()) {
		return "", time.Time{}, platform.NotFound("No cover.")
	}
	var until time.Time
	if exp.Valid {
		until, _ = time.Parse(time.RFC3339Nano, exp.String)
		if !until.After(s.Clock.Now()) {
			return "", time.Time{}, platform.NotFound("No cover.")
		}
	}
	return p, until, nil
}
