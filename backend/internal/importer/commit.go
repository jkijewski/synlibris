package importer

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Loans is the part of lending the import uses: loans of lent and
// borrowed copies from a SynLibris file, with friends found or added by
// name; direction out = lent out, in = borrowed; dates YYYY-MM-DD ("" =
// today, no due date).
type Loans interface {
	ImportLoanTx(ctx context.Context, tx *sql.Tx, a identity.Actor, batch, copyID, itemID, direction, friend, startedOn, dueOn string) error
	UndoImportTx(ctx context.Context, tx *sql.Tx, a identity.Actor, batch string) error
}

// Commit writes the import in one transaction (IMP-040).
func (s *Service) Commit(ctx context.Context, a identity.Actor, tok string, mapping map[string]string, d Decisions) (*Batch, error) {
	u, err := s.get(a, tok)
	if err != nil {
		return nil, err
	}
	if mapping == nil {
		_, mapping = DetectMapping(u.table, u.name)
	}
	if err := ValidateMapping(u.table.Header, mapping); err != nil {
		return nil, err
	}
	all := Build(u.table, mapping, u.format)
	var rows []Row
	skipped := 0
	for _, r := range all {
		if r.Skip != "" {
			skipped++
			continue
		}
		rows = append(rows, r)
	}
	existing, err := s.existing(ctx, rows)
	if err != nil {
		return nil, err
	}
	accept := map[int]bool{}
	for _, n := range d.AcceptFixes {
		accept[n] = true
	}
	now := s.Clock.Now()
	ts := storage.Now(now)
	bid := platform.NewID()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO import_batch (id, file_name, format, rows, items, state, created_by, created_at, skipped) VALUES (?,?,?,?,0,'running',?,?,?)`,
		bid, clip(u.name, 200), u.format, len(all), a.UserID, ts, skipped); err != nil {
		return nil, err
	}
	c := &committer{ctx: ctx, s: s, tx: tx, a: a, now: now, batch: bid}
	made := map[string]string{} // row key -> item id created in this batch
	filled := map[string]bool{}
	for _, r := range rows {
		if r.Problem == "no_title" {
			continue
		}
		if r.Problem != "" && d.Problems == "skip" && !accept[r.N] {
			continue
		}
		if accept[r.N] && r.Suggestion != "" {
			if code, ok := lookup.Normalize(r.Suggestion); ok {
				r.code, r.ISBN, r.Problem = &code, code.ISBN13, ""
			}
		}
		if e, ok := existing[r.N]; ok {
			switch d.Existing {
			case "copy":
				if err := c.copies(r, e.ItemID, r.Copy.count(), 0); err != nil {
					return nil, err
				}
				if err := c.marks(r, e.ItemID); err != nil {
					return nil, err
				}
			case "fill":
				if filled[e.ItemID] {
					continue
				}
				filled[e.ItemID] = true
				ch, err := s.Catalog.FillEmptyTx(ctx, tx, a, e.ItemID, itemInput(r))
				if err != nil {
					return nil, fmt.Errorf("row %d: %w", r.N, err)
				}
				if err := c.marks(r, e.ItemID); err != nil {
					return nil, err
				}
				if ch {
					c.filled++
				}
			}
			continue
		}
		if id, ok := made[r.key()]; ok {
			// a SynLibris file's rows of one item are always its copies
			if d.Duplicates == "one" && !strings.HasPrefix(r.key(), "id:") {
				continue
			}
			if err := c.copies(r, id, r.Copy.count(), 0); err != nil {
				return nil, err
			}
			continue
		}
		in := itemInput(r)
		in.Copy = r.Copy.input()
		id, err := s.Catalog.CreateTx(ctx, tx, a, in)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", r.N, err)
		}
		made[r.key()] = id
		c.items++
		if _, err := tx.ExecContext(ctx, `INSERT INTO import_item (batch_id, item_id, row, created) VALUES (?,?,?,1)`, bid, id, r.N); err != nil {
			return nil, err
		}
		cs, err := s.Catalog.CopiesOfTx(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if len(cs) > 0 {
			if err := c.copyState(r, id, cs[0].ID); err != nil {
				return nil, fmt.Errorf("row %d: %w", r.N, err)
			}
		}
		if n := r.Copy.count(); n > 1 {
			if err := c.copies(r, id, n-1, 1); err != nil {
				return nil, err
			}
		}
		if err := c.marks(r, id); err != nil {
			return nil, err
		}
		if err := s.Jobs.EnqueueTx(ctx, tx, "import_enrich", map[string]string{"batch_id": bid, "item_id": id}); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE import_batch SET items=?, filled=?, loans=? WHERE id=?`, c.items, c.filled, c.loans, bid); err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, now, a, "import", bid, "", "import", nil, map[string]any{"file": u.name, "items": c.items, "copies": c.added,
		"filled": c.filled, "loans": c.loans, "skipped": skipped}); err != nil {
		return nil, err
	}
	if c.items == 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE import_batch SET state='done' WHERE id=?`, bid); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.Jobs.Wake()
	s.mu.Lock()
	delete(s.uploads, tok)
	s.mu.Unlock()
	return s.Get(ctx, a, bid)
}

// committer writes one batch's rows inside its transaction.
type committer struct {
	ctx                         context.Context
	s                           *Service
	tx                          *sql.Tx
	a                           identity.Actor
	now                         time.Time
	batch                       string
	items, added, filled, loans int
}

// copies adds n copies of row r to an item, recorded for Undo. The second
// and later copies of one row (from 1: the row created the item with its
// first copy) are recorded under negative row numbers: one record per row
// and item otherwise.
func (c *committer) copies(r Row, itemID string, n, from int) error {
	for k := from; k < from+n; k++ {
		cid, err := c.s.Catalog.AddCopyTx(c.ctx, c.tx, c.a, itemID, *r.Copy.input())
		if err != nil {
			return fmt.Errorf("row %d: %w", r.N, err)
		}
		row := r.N
		if k > 0 {
			row = -(r.N*100 + k)
		}
		if _, err := c.tx.ExecContext(c.ctx, `INSERT INTO import_item (batch_id, item_id, row, created, copy_id) VALUES (?,?,?,0,?)`, c.batch, itemID, row, cid); err != nil {
			return err
		}
		c.added++
		if err := c.copyState(r, itemID, cid); err != nil {
			return fmt.Errorf("row %d: %w", r.N, err)
		}
	}
	return nil
}

// copyState gives a new copy the file's status: a loan with the friend
// named (added to the friends list when new), or former with its reason.
func (c *committer) copyState(r Row, itemID, copyID string) error {
	switch r.Copy.Status {
	case catalog.StatusLentOut, catalog.StatusBorrowed:
		if c.s.Loans == nil {
			return nil
		}
		dir := "out"
		if r.Copy.Status == catalog.StatusBorrowed {
			dir = "in"
		}
		friend := r.Copy.Friend
		if friend == "" {
			friend = "Unknown"
		}
		if err := c.s.Loans.ImportLoanTx(c.ctx, c.tx, c.a, c.batch, copyID, itemID, dir, friend, r.Copy.LoanSince, r.Copy.LoanDue); err != nil {
			return err
		}
		c.loans++
	case catalog.StatusFormer:
		return c.s.Catalog.ImportFormerTx(c.ctx, c.tx, c.a, copyID, r.Copy.LeftReason, r.Copy.LeftOn)
	}
	return nil
}

// marks gives the importing owner the row's reading state, date read and
// rating, where the owner has none yet.
func (c *committer) marks(r Row, itemID string) error {
	if r.ReadState == "" && r.Rating == 0 && r.DateRead == "" {
		return nil
	}
	date := ""
	if r.ReadState == "read" {
		date = r.DateRead
	}
	return c.s.Catalog.ImportMarksTx(c.ctx, c.tx, itemID, c.a.UserID, r.ReadState, date, r.Rating, c.now)
}
