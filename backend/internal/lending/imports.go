package lending

import (
	"context"
	"database/sql"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Loans read from an import file (IMP-030): the loans are
// recreated and friends who are not on the list yet are added. They belong to the
// import batch, so Undo import removes them with the friends it added.

// ImportLoanTx opens a loan for a copy the import just added: out = the copy
// (at home) is lent to friend, in = the copy (borrowed) is from friend. The
// friend is the one with that name on the list, or is added. startedOn ""
// is today; dueOn "" is no date.
func (s *Service) ImportLoanTx(ctx context.Context, tx *sql.Tx, a identity.Actor, batch, copyID, itemID, direction, friend, startedOn, dueOn string) error {
	if direction != Out && direction != In {
		return platform.Invalid("bad_direction", "Direction is out (lend) or in (borrowed).")
	}
	name := clean(friend, 120)
	if name == "" {
		name = "Unknown"
	}
	now := s.Clock.Now()
	ts := storage.Now(now)
	var friendID string
	err := tx.QueryRowContext(ctx, `SELECT id FROM lend_friend WHERE name_folded=? AND deleted_at IS NULL ORDER BY created_at LIMIT 1`,
		platform.Fold(name)).Scan(&friendID)
	if isNoRows(err) {
		friendID = platform.NewID()
		_, err = tx.ExecContext(ctx, `INSERT INTO lend_friend (id, name, name_folded, created_by, created_at, updated_at, import_batch) VALUES (?,?,?,?,?,?,?)`,
			friendID, name, platform.Fold(name), a.UserID, ts, ts, batch)
		if err == nil {
			err = record(ctx, tx, now, a, "friend", friendID, "", "create", nil, map[string]any{"name": name, "import": batch})
		}
	}
	if err != nil {
		return err
	}
	if direction == Out {
		if err := s.Catalog.SetLoanStatusTx(ctx, tx, a, now, copyID, catalog.LoanStatus{From: catalog.StatusInLibrary, To: catalog.StatusLentOut, Op: "lent"}); err != nil {
			return err
		}
	}
	started := s.today().Format(dateLayout)
	if d, ok := parseDate(strings.TrimSpace(startedOn)); ok {
		started = d.Format(dateLayout)
	}
	due := ""
	if d, ok := parseDate(strings.TrimSpace(dueOn)); ok {
		due = d.Format(dateLayout)
	}
	id := platform.NewID()
	if _, err := tx.ExecContext(ctx, `INSERT INTO lend_loan (id, copy_id, item_id, direction, friend_id, started_on, due_on, due_soon_days, created_by, created_at, updated_at, import_batch)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, id, copyID, itemID, direction, friendID, started, nz(due), s.Defaults(ctx).DueSoonDays, a.UserID, ts, ts, batch); err != nil {
		return err
	}
	return record(ctx, tx, now, a, "loan", id, itemID, "create", nil, map[string]any{"direction": direction, "friend_id": friendID, "due_on": due, "import": batch})
}

// UndoImportTx removes the loans an import opened and the friends it added
// that have no other loans.
func (s *Service) UndoImportTx(ctx context.Context, tx *sql.Tx, a identity.Actor, batch string) error {
	now := s.Clock.Now()
	rs, err := tx.QueryContext(ctx, `SELECT id, item_id FROM lend_loan WHERE import_batch=?`, batch)
	if err != nil {
		return err
	}
	type loan struct{ id, item string }
	var loans []loan
	for rs.Next() {
		var l loan
		if err := rs.Scan(&l.id, &l.item); err != nil {
			rs.Close()
			return err
		}
		loans = append(loans, l)
	}
	rs.Close()
	for _, l := range loans {
		if _, err := tx.ExecContext(ctx, `DELETE FROM lend_loan WHERE id=?`, l.id); err != nil {
			return err
		}
		if err := record(ctx, tx, now, a, "loan", l.id, l.item, "delete", nil, map[string]any{"import_undone": batch}); err != nil {
			return err
		}
	}
	ts := storage.Now(now)
	_, err = tx.ExecContext(ctx, `UPDATE lend_friend SET name=NULL, name_folded=NULL, phone=NULL, email=NULL, note=NULL, channel='', deleted_at=?, updated_at=?
		WHERE import_batch=? AND deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM lend_loan l WHERE l.friend_id=lend_friend.id)`, ts, ts, batch)
	if err != nil {
		return err
	}
	return s.ForgetDeletedTx(ctx, tx)
}
