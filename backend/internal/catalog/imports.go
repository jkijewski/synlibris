package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// What the importer asks of the catalogue inside its batch's transaction
// (IMP-030, IMP-040): the owner checked rights before.

// LiveTitle returns the title of an item in the library (not deleted); ok
// is false when there is none with that id (a SynLibris file read back).
func (s *Service) LiveTitle(ctx context.Context, id string) (title string, ok bool, err error) {
	err = s.DB.R.QueryRowContext(ctx, `SELECT title FROM catalog_item WHERE id=? AND deleted_at IS NULL`, id).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return title, err == nil, err
}

// FillEmptyTx fills an item's empty fields from an imported row ("fill
// empty fields from the file", IMP-030): text and numbers that are empty,
// people when the item has none, codes it does not have yet, details
// (subjects) it lacks. Nothing that has a value is changed. changed is
// false when there was nothing to fill.
func (s *Service) FillEmptyTx(ctx context.Context, tx *sql.Tx, a identity.Actor, id string, in ItemInput) (changed bool, err error) {
	var cur struct {
		sub, orig, pub, lang, ed, fmt, desc, notes, series, seriesNo, extra string
		year, pages, runtime                                                int
	}
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(subtitle,''), COALESCE(original_title,''), COALESCE(publisher,''), COALESCE(published_year,0),
		COALESCE(language,''), COALESCE(edition,''), COALESCE(format_detail,''), COALESCE(pages,0), COALESCE(runtime,0), COALESCE(description,''),
		COALESCE(notes,''), COALESCE(series_name,''), COALESCE(series_number,''), extra FROM catalog_item WHERE id=? AND deleted_at IS NULL`, id).
		Scan(&cur.sub, &cur.orig, &cur.pub, &cur.year, &cur.lang, &cur.ed, &cur.fmt, &cur.pages, &cur.runtime, &cur.desc, &cur.notes,
			&cur.series, &cur.seriesNo, &cur.extra)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // deleted meanwhile
	}
	if err != nil {
		return false, err
	}
	var sets []string
	var args []any
	oldV, newV := map[string]any{}, map[string]any{}
	str := func(col, have, v string, max int) {
		if v = clean(v, max); have != "" || v == "" {
			return
		}
		sets, args = append(sets, col+"=?"), append(args, v)
		oldV[col], newV[col] = nil, v
	}
	num := func(col string, have, v int) {
		if have != 0 || v <= 0 {
			return
		}
		sets, args = append(sets, col+"=?"), append(args, v)
		oldV[col], newV[col] = nil, v
	}
	str("subtitle", cur.sub, in.Subtitle, 500)
	str("original_title", cur.orig, in.OriginalTitle, 500)
	str("publisher", cur.pub, in.Publisher, 300)
	num("published_year", cur.year, in.PublishedYear)
	str("language", cur.lang, in.Language, 20)
	str("edition", cur.ed, in.Edition, 200)
	str("format_detail", cur.fmt, in.FormatDetail, 200)
	num("pages", cur.pages, in.Pages)
	num("runtime", cur.runtime, in.Runtime)
	str("description", cur.desc, in.Description, 20000)
	str("notes", cur.notes, in.Notes, 20000)
	str("series_name", cur.series, in.SeriesName, 300)
	str("series_number", cur.seriesNo, in.SeriesNumber, 30)
	// details the item lacks (subjects); the import's own notes stay out
	ex, add := map[string]any{}, map[string]any{}
	_ = json.Unmarshal([]byte(cur.extra), &ex)
	_ = json.Unmarshal(in.Extra, &add)
	exChanged := false
	for k, v := range add {
		if strings.HasPrefix(k, "import_") {
			continue
		}
		if _, ok := ex[k]; !ok {
			ex[k] = v
			exChanged = true
		}
	}
	if exChanged {
		b, _ := json.Marshal(ex)
		sets, args = append(sets, "extra=?"), append(args, string(b))
		oldV["extra"], newV["extra"] = cur.extra, string(b)
	}
	var people int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_contributor WHERE item_id=?`, id).Scan(&people); err != nil {
		return false, err
	}
	if people == 0 && len(in.Contributors) > 0 {
		if err := setContributors(ctx, tx, id, in.Contributors); err != nil {
			return false, err
		}
		newV["contributors"] = in.Contributors
	}
	var codes []Identifier
	for _, i := range in.Identifiers {
		k, v := clean(i.Kind, 30), clean(i.Value, 100)
		if k == "isbn13" || k == "isbn10" || k == "ean" || k == "upc" || k == "issn" {
			v = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(v))
		}
		if k == "" || v == "" {
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO catalog_identifier VALUES (?,?,?)`, id, k, v)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			codes = append(codes, Identifier{Kind: k, Value: v})
		}
	}
	if len(codes) > 0 {
		newV["identifiers"] = codes
	}
	if len(newV) == 0 {
		return false, nil
	}
	now := s.Clock.Now()
	sets = append(sets, "version=version+1", "updated_at=?", "updated_by=?")
	args = append(args, storage.Now(now), a.UserID, id)
	if _, err := tx.ExecContext(ctx, `UPDATE catalog_item SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...); err != nil {
		return false, err
	}
	if err := reindex(ctx, tx, id); err != nil {
		return false, err
	}
	return true, audit.Record(ctx, tx, now, a, "item", id, id, "import_fill", oldV, newV)
}

// ImportMarksTx gives a person an imported reading state (read, partly),
// date read and rating (1–5), filling only what their marks lack: an
// import never overwrites marks someone set by hand.
func (s *Service) ImportMarksTx(ctx context.Context, tx *sql.Tx, itemID, userID, status, finishedOn string, rating int, now time.Time) error {
	if status != "read" && status != "partly" {
		status = ""
	}
	if rating < 0 || rating > 5 {
		rating = 0
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO reading_mark (item_id, user_id, status, finished_on, rating, updated_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(item_id, user_id) DO UPDATE SET
		status=CASE WHEN COALESCE(reading_mark.status,'') IN ('','not_read') AND excluded.status IS NOT NULL THEN excluded.status ELSE reading_mark.status END,
		finished_on=COALESCE(NULLIF(reading_mark.finished_on,''), excluded.finished_on),
		rating=CASE WHEN COALESCE(reading_mark.rating,0)=0 THEN excluded.rating ELSE reading_mark.rating END,
		updated_at=excluded.updated_at`,
		itemID, userID, nz(status), nz(clean(finishedOn, 10)), nzi(rating), storage.Now(now))
	return err
}

// ImportFormerTx makes a copy that the file lists as former (sold, given
// away …) former, with its reason and date when the file has them.
func (s *Service) ImportFormerTx(ctx context.Context, tx *sql.Tx, a identity.Actor, copyID, reason, date string) error {
	if !FormerReasons[reason] {
		reason = ""
	}
	now := s.Clock.Now()
	var itemID string
	if err := tx.QueryRowContext(ctx, `SELECT item_id FROM catalog_copy WHERE id=?`, copyID).Scan(&itemID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET status='former', former_reason=?, former_date=?, version=version+1, updated_at=? WHERE id=?`,
		nz(reason), nz(clean(date, 10)), storage.Now(now), copyID); err != nil {
		return err
	}
	return audit.Record(ctx, tx, now, a, "copy", copyID, itemID, "former", nil, map[string]any{"status": StatusFormer, "reason": reason, "imported": true})
}
