package exchange

import (
	"context"
	"database/sql"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/backup"
	"github.com/jkijewski/synlibris/backend/internal/covers"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/recheck"
	"github.com/jkijewski/synlibris/backend/internal/wish"
)

// ClearWord is what the owner types to confirm "Clear all data".
const ClearWord = "DELETE"

// Cleared says what "Clear all data" did.
type Cleared struct {
	Backup   string   `json:"backup"` // the checked copy made first, in backups/
	Contents Contents `json:"contents"`
}

// Clear deletes the library's data (EXP-130): items,
// copies, people, locations, marks, friends, loans, wishlists, history,
// import batches, re-check and cover runs and shared lists. Accounts,
// paired phones, settings, API keys and the catalogue cache stay. A checked
// copy of the database is made first; without a good copy nothing is
// deleted, and the copy can be restored like any backup.
func (s *Service) Clear(ctx context.Context, a identity.Actor, confirm string) (*Cleared, error) {
	if err := owner(a); err != nil {
		return nil, err
	}
	if confirm != ClearWord {
		return nil, platform.Invalid("not_confirmed", "Type DELETE in capital letters to confirm.")
	}
	out := &Cleared{}
	if err := s.snapshot(ctx, Options{}, func(l *Library, _ *sql.Tx) error { out.Contents = l.Contents; return nil }); err != nil {
		return nil, err
	}
	info, err := s.Backups.Make(ctx, backup.BeforeClear)
	if err != nil {
		return nil, platform.Invalid("no_backup", "Nothing was deleted: the copy made first failed its check ("+err.Error()+").")
	}
	out.Backup = info.Name
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, clear := range []func() error{
		func() error { return s.Lending.ClearTx(ctx, tx) },
		func() error { return s.Wish.ClearTx(ctx, tx) },
		func() error { return s.Shares.ClearTx(ctx, tx) },
		func() error { return s.Importer.ClearTx(ctx, tx) },
		func() error { return s.Recheck.ClearTx(ctx, tx) },
		func() error { return s.Covers.ClearTx(ctx, tx) },
		func() error { return s.Catalog.ClearTx(ctx, tx) },
		func() error { return audit.ClearTx(ctx, tx) },
		func() error {
			return s.Jobs.DropKindsTx(ctx, tx, "fetch_cover", covers.JobKind, "import_enrich", recheck.JobKind, wish.CoverJob)
		},
	} {
		if err := clear(); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}
