package lending

import (
	"context"
	"database/sql"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// The friends list and the loans in the open export, the import into an
// empty library, and "Clear all data" (EXP-010, EXP-120, EXP-130). Friends'
// contact details are exported in full.

var (
	friendColumns = []string{"id", "name", "name_folded", "phone", "email", "note", "channel", "created_by", "created_at", "updated_at", "deleted_at"}
	loanColumns   = []string{"id", "copy_id", "item_id", "direction", "friend_id", "started_on", "due_on", "reminders", "due_soon_days", "note",
		"last_reminded_at", "created_by", "created_at", "returned_at", "returned_by", "return_condition", "closed_reason", "version", "updated_at"}
)

// Dump is the friends list and every loan, open and closed.
type Dump struct {
	Friends []storage.Row `json:"friends"`
	Loans   []storage.Row `json:"loans"`
}

// DumpTx reads friends and loans inside the caller's read transaction.
func (s *Service) DumpTx(ctx context.Context, q storage.Queryer) (*Dump, error) {
	d := &Dump{}
	var err error
	if d.Friends, err = storage.Rows(ctx, q, storage.Kinds{}, `SELECT id, name, name_folded, phone, email, note, channel, created_by, created_at, updated_at, deleted_at
		FROM lend_friend ORDER BY created_at, id`); err != nil {
		return nil, err
	}
	d.Loans, err = storage.Rows(ctx, q, storage.Kinds{Bool: []string{"reminders"}}, `SELECT id, copy_id, item_id, direction, friend_id, started_on, due_on, reminders,
		due_soon_days, note, last_reminded_at, created_by, created_at, returned_at, returned_by, return_condition, closed_reason, version, updated_at
		FROM lend_loan ORDER BY created_at, id`)
	return d, err
}

// CountTx counts friends and loans (an import needs both at zero).
func (s *Service) CountTx(ctx context.Context, tx *sql.Tx) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM lend_friend) + (SELECT COUNT(*) FROM lend_loan)`).Scan(&n)
	return n, err
}

// LoadTx writes friends and loans, keeping their ids.
func (s *Service) LoadTx(ctx context.Context, tx *sql.Tx, d *Dump, user func(string) string) error {
	for _, f := range d.Friends {
		if v := storage.Str(f, "created_by"); v != "" {
			f["created_by"] = user(v)
		}
		if storage.Str(f, "name_folded") == "" && storage.Str(f, "name") != "" {
			f["name_folded"] = platform.Fold(storage.Str(f, "name"))
		}
		if err := storage.Insert(ctx, tx, "INSERT INTO lend_friend", friendColumns, f); err != nil {
			return err
		}
	}
	for _, l := range d.Loans {
		for _, k := range []string{"created_by", "returned_by"} {
			if v := storage.Str(l, k); v != "" {
				l[k] = user(v)
			}
		}
		if err := storage.Insert(ctx, tx, "INSERT INTO lend_loan", loanColumns, l); err != nil {
			return err
		}
	}
	return nil
}

// ClearTx deletes every loan and friend.
func (s *Service) ClearTx(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM lend_loan`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM lend_friend`)
	return err
}
