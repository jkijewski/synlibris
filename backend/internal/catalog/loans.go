package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// CopyRef is what the lending module needs to know about a copy (LEND-030..050).
type CopyRef struct {
	ID          string
	ItemID      string
	Status      string
	Title       string
	ItemDeleted bool
}

// CopyLeftHook is told, inside the catalogue's transaction, that a copy left
// the library (removed as sold, lost …, or deleted as a mistake), so a
// module that keeps something about the copy can close it. reason is the
// former reason or "delete_record".
type CopyLeftHook func(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, copyID, reason string) error

const copyRefSQL = `SELECT c.id, c.item_id, c.status, i.title, i.deleted_at IS NOT NULL FROM catalog_copy c JOIN catalog_item i ON i.id=c.item_id`

// CopyRefTx reads one live copy.
func (s *Service) CopyRefTx(ctx context.Context, tx *sql.Tx, copyID string) (*CopyRef, error) {
	var c CopyRef
	err := tx.QueryRowContext(ctx, copyRefSQL+` WHERE c.id=? AND c.deleted_at IS NULL`, copyID).Scan(&c.ID, &c.ItemID, &c.Status, &c.Title, &c.ItemDeleted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, platform.NotFound("No such copy.")
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CopiesOfTx lists an item's live copies, oldest first.
func (s *Service) CopiesOfTx(ctx context.Context, tx *sql.Tx, itemID string) ([]CopyRef, error) {
	rows, err := tx.QueryContext(ctx, copyRefSQL+` WHERE c.item_id=? AND c.deleted_at IS NULL ORDER BY c.created_at, c.id`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CopyRef
	for rows.Next() {
		var c CopyRef
		if err := rows.Scan(&c.ID, &c.ItemID, &c.Status, &c.Title, &c.ItemDeleted); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LoanStatus is a copy's status change made by lending.
type LoanStatus struct {
	From      string // the status the copy must have now
	To        string // in_library, lent_out or former (returned to its owner)
	Condition string // optional condition on return (LEND-040)
	FormerTo  string // whom a borrowed copy went back to
	Op        string // the history entry: lent, returned, borrowed_back
}

// SetLoanStatusTx changes a copy's status for a loan, in the caller's
// transaction (CAT-040: status changes come from lending, returning or
// removing). It fails when the copy no longer has the expected status.
func (s *Service) SetLoanStatusTx(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, copyID string, ls LoanStatus) error {
	if ls.Condition != "" && !Conditions[ls.Condition] {
		return platform.Invalid("bad_condition", "Unknown condition.")
	}
	c, err := s.CopyRefTx(ctx, tx, copyID)
	if err != nil {
		return err
	}
	if c.Status != ls.From {
		return platform.Invalid("copy_changed", "This copy's status changed meanwhile. Reload and try again.")
	}
	ts := storage.Now(now)
	switch ls.To {
	case StatusInLibrary, StatusLentOut:
		_, err = tx.ExecContext(ctx, `UPDATE catalog_copy SET status=?, condition=COALESCE(?, condition), version=version+1, updated_at=? WHERE id=?`,
			ls.To, nz(ls.Condition), ts, copyID)
	case StatusFormer:
		_, err = tx.ExecContext(ctx, `UPDATE catalog_copy SET status='former', former_reason='returned_to_owner', former_date=?, former_to=?,
			condition=COALESCE(?, condition), version=version+1, updated_at=? WHERE id=?`,
			now.In(time.Local).Format("2006-01-02"), nz(clean(ls.FormerTo, 200)), nz(ls.Condition), ts, copyID)
	default:
		return platform.Invalid("bad_status", "Unknown copy status.")
	}
	if err != nil {
		return err
	}
	return audit.Record(ctx, tx, now, a, "copy", copyID, c.ItemID, ls.Op, map[string]any{"status": ls.From}, map[string]any{"status": ls.To})
}
