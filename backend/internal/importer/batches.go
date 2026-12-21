package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Batch is one import with its enrichment progress (IMP-040, IMP-070).
type Batch struct {
	ID        string         `json:"id"`
	FileName  string         `json:"file_name"`
	Format    string         `json:"format"`
	Rows      int            `json:"rows"`
	Items     int            `json:"items"`
	Copies    int            `json:"copies"`
	Filled    int            `json:"filled"`  // items already in the library whose empty fields the file filled
	Loans     int            `json:"loans"`   // loans recreated from the file
	Skipped   int            `json:"skipped"` // rows left out: want-to-read books, Libib's games
	State     string         `json:"state"`   // running, paused, done, undone
	CreatedAt string         `json:"created_at"`
	UndoUntil string         `json:"undo_until,omitempty"`
	UndoneAt  string         `json:"undone_at,omitempty"`
	Checked   int            `json:"checked"`   // looked up
	Found     int            `json:"found"`     // a catalogue had it
	NotFound  int            `json:"not_found"` // no source had it
	NoCode    int            `json:"no_code"`   // no ISBN to look up
	Postponed int            `json:"postponed"` // sources paused or out of budget
	Covers    int            `json:"covers"`    // items with a cover now
	Waiting   int            `json:"waiting"`   // lookups still queued
	Repaired  int            `json:"repaired"`  // bad ISBNs replaced by the edition found (IMP-080)
	BadISBN   int            `json:"bad_isbn"`  // bad ISBNs left for the owner: the report
	Sources   map[string]int `json:"sources"`
}

// UndoDays is how long an import can be undone (IMP-040).
const UndoDays = 30

// List returns the batches, newest first.
func (s *Service) List(ctx context.Context, a identity.Actor) ([]Batch, error) {
	if !a.IsOwner() {
		return nil, platform.Forbidden("Only the owner sees imports.")
	}
	rs, err := s.DB.R.QueryContext(ctx, `SELECT id FROM import_batch ORDER BY created_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rs.Next() {
		var id string
		rs.Scan(&id)
		ids = append(ids, id)
	}
	rs.Close()
	out := []Batch{}
	for _, id := range ids {
		b, err := s.Get(ctx, a, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, nil
}

// Get returns one batch with progress.
func (s *Service) Get(ctx context.Context, a identity.Actor, id string) (*Batch, error) {
	if !a.IsOwner() {
		return nil, platform.Forbidden("Only the owner sees imports.")
	}
	var b Batch
	var undone sql.NullString
	err := s.DB.R.QueryRowContext(ctx, `SELECT id, file_name, format, rows, items, filled, loans, skipped, state, created_at, undone_at FROM import_batch WHERE id=?`, id).
		Scan(&b.ID, &b.FileName, &b.Format, &b.Rows, &b.Items, &b.Filled, &b.Loans, &b.Skipped, &b.State, &b.CreatedAt, &undone)
	if err == sql.ErrNoRows {
		return nil, platform.NotFound("No such import.")
	}
	if err != nil {
		return nil, err
	}
	b.UndoneAt = undone.String
	if t, err := time.Parse(time.RFC3339Nano, b.CreatedAt); err == nil && !undone.Valid {
		b.UndoUntil = storage.Now(t.Add(UndoDays * 24 * time.Hour))
	}
	b.Sources = map[string]int{}
	rs, err := s.DB.R.QueryContext(ctx, `SELECT item_id, created, COALESCE(result,''), enriched_at IS NOT NULL, COALESCE(json_extract(repair,'$.outcome'),'')
		FROM import_item WHERE batch_id=?`, id)
	if err != nil {
		return nil, err
	}
	type row struct {
		item              string
		created, enriched bool
		res, repair       string
	}
	var rows []row
	var ids []string
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.item, &r.created, &r.res, &r.enriched, &r.repair); err != nil {
			rs.Close()
			return nil, err
		}
		rows = append(rows, r)
		ids = append(ids, r.item)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	briefs, err := s.Catalog.Briefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		it, ok := briefs[r.item]
		if !ok {
			continue // not in the catalogue at all
		}
		created, enriched, cover, res, repair := r.created, r.enriched, it.HasCover, r.res, r.repair
		if !created {
			b.Copies++
			continue
		}
		switch repair {
		case "":
		case "repaired":
			b.Repaired++
		default:
			b.BadISBN++
		}
		if cover {
			b.Covers++
		}
		switch {
		case strings.HasPrefix(res, "found:"):
			b.Found++
			b.Sources[strings.TrimPrefix(res, "found:")]++
		case res == "not_found":
			b.NotFound++
		case res == "no_code":
			b.NoCode++
		case res == "postponed":
			b.Postponed++
		}
		if enriched {
			b.Checked++
		} else if res != "postponed" {
			b.Waiting++
		}
	}
	return &b, nil
}

// ReportRow is one line of an import's bad-ISBN report (IMP-080).
type ReportRow struct {
	Row     int    `json:"row"`
	ItemID  string `json:"item_id"`
	Title   string `json:"title"`
	Authors string `json:"authors,omitempty"`
	Repair
}

// Report lists the batch's bad ISBNs: repaired ones first-hand, the rest
// with what the catalogues propose (IMP-080).
func (s *Service) Report(ctx context.Context, a identity.Actor, id string) ([]ReportRow, error) {
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	rs, err := s.DB.R.QueryContext(ctx, `SELECT row, item_id, repair FROM import_item
		WHERE batch_id=? AND created=1 AND repair IS NOT NULL ORDER BY row`, id)
	if err != nil {
		return nil, err
	}
	var all []ReportRow
	var ids []string
	for rs.Next() {
		var r ReportRow
		var js string
		if err := rs.Scan(&r.Row, &r.ItemID, &js); err != nil {
			rs.Close()
			return nil, err
		}
		if json.Unmarshal([]byte(js), &r.Repair) == nil {
			all = append(all, r)
			ids = append(ids, r.ItemID)
		}
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	briefs, err := s.Catalog.Briefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := []ReportRow{}
	for _, r := range all {
		if it, ok := briefs[r.ItemID]; ok && !it.Deleted {
			r.Title = it.Title
			out = append(out, r)
		}
	}
	for i := range out {
		if it, err := s.Catalog.Get(ctx, a, out[i].ItemID); err == nil {
			out[i].Authors = strings.Join(authorsOf(it), "; ")
		}
	}
	return out, nil
}

// Recheck runs the bad-ISBN repair again for an earlier import: rows
// imported with a bad ISBN, rows no catalogue found, and rows already in
// the report (IMP-080).
func (s *Service) Recheck(ctx context.Context, a identity.Actor, id string) (*Batch, error) {
	b, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if b.State == "undone" {
		return nil, platform.Invalid("undone", "This import was undone.")
	}
	// items the import marked as having a mistyped or unreadable ISBN
	rs, err := s.DB.R.QueryContext(ctx, `SELECT item_id FROM import_item WHERE batch_id=? AND created=1`, id)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rs.Next() {
		var x string
		if err := rs.Scan(&x); err != nil {
			rs.Close()
			return nil, err
		}
		ids = append(ids, x)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	briefs, err := s.Catalog.Briefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	problem := []string{}
	for _, it := range briefs {
		if it.ImportProblem == "mistyped" || it.ImportProblem == "unreadable" {
			problem = append(problem, it.ID)
		}
	}
	pj, _ := json.Marshal(problem)
	if _, err := s.DB.W.ExecContext(ctx, `UPDATE import_item SET enriched_at=NULL, result=NULL, repair=NULL
		WHERE batch_id=? AND created=1 AND (COALESCE(json_extract(repair,'$.outcome'),'repaired')<>'repaired' OR result IN ('not_found','bad_isbn')
		OR item_id IN (SELECT value FROM json_each(?)))`, id, string(pj)); err != nil {
		return nil, err
	}
	return s.Resume(ctx, a, id)
}

// Undo removes the whole batch within 30 days (IMP-040).
func (s *Service) Undo(ctx context.Context, a identity.Actor, id string) (*Batch, error) {
	b, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if b.State == "undone" {
		return b, nil
	}
	if b.UndoUntil != "" && storage.Now(s.Clock.Now()) > b.UndoUntil {
		return nil, platform.Invalid("too_late", fmt.Sprintf("Imports can be undone for %d days.", UndoDays))
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	type it struct {
		item, copy string
		created    bool
	}
	var list []it
	rs, err := tx.QueryContext(ctx, `SELECT item_id, COALESCE(copy_id,''), created FROM import_item WHERE batch_id=?`, id)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var x it
		rs.Scan(&x.item, &x.copy, &x.created)
		list = append(list, x)
	}
	rs.Close()
	for _, x := range list {
		if x.created {
			if live, err := s.Catalog.IsLiveTx(ctx, tx, x.item); err != nil || !live {
				continue
			}
			if err := s.Catalog.SetDeletedTx(ctx, tx, a, x.item, true); err != nil {
				return nil, err
			}
		} else if x.copy != "" {
			if err := s.Catalog.DropCopyTx(ctx, tx, x.copy, now); err != nil {
				return nil, err
			}
		}
	}
	if s.Loans != nil {
		if err := s.Loans.UndoImportTx(ctx, tx, a, id); err != nil {
			return nil, err
		}
	}
	if err := s.dropJobs(ctx, tx, id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE import_batch SET state='undone', undone_at=? WHERE id=?`, storage.Now(now), id); err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, now, a, "import", id, "", "undo", nil, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

func (s *Service) dropJobs(ctx context.Context, tx *sql.Tx, batch string) error {
	return s.Jobs.DropQueuedTx(ctx, tx, "import_enrich", "batch_id", batch)
}

// Pause stops the background lookups of a batch (IMP-070).
func (s *Service) Pause(ctx context.Context, a identity.Actor, id string) (*Batch, error) {
	b, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if b.State != "running" {
		return b, nil
	}
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.dropJobs(ctx, tx, id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE import_batch SET state='paused' WHERE id=?`, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

// Resume queues the lookups not done yet; cached answers are reused.
func (s *Service) Resume(ctx context.Context, a identity.Actor, id string) (*Batch, error) {
	b, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if b.State == "undone" {
		return nil, platform.Invalid("undone", "This import was undone.")
	}
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.dropJobs(ctx, tx, id); err != nil {
		return nil, err
	}
	rs, err := tx.QueryContext(ctx, `SELECT item_id FROM import_item WHERE batch_id=? AND created=1 AND enriched_at IS NULL ORDER BY row`, id)
	if err != nil {
		return nil, err
	}
	var items []string
	for rs.Next() {
		var x string
		rs.Scan(&x)
		items = append(items, x)
	}
	rs.Close()
	for _, it := range items {
		if err := s.Jobs.EnqueueTx(ctx, tx, "import_enrich", map[string]string{"batch_id": id, "item_id": it}); err != nil {
			return nil, err
		}
	}
	state := "running"
	if len(items) == 0 {
		state = "done"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE import_batch SET state=? WHERE id=?`, state, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.Jobs.Wake()
	return s.Get(ctx, a, id)
}

// ClearTx deletes every import batch and its rows ("Clear all data",
// EXP-130): with the items gone there is nothing left to undo or enrich.
func (s *Service) ClearTx(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM import_item`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM import_batch`)
	return err
}
