package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	"github.com/jkijewski/synlibris/backend/internal/secrets"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// keepKeyWithPassword runs whenever the owner's password is known: at sign-in
// and when it is set. It keeps a copy of the API-key encryption key in the
// database, wrapped with the owner's password, so the keys stay encrypted in
// every backup and a database restored on another NAS (whose key file is new)
// gets its API keys back at the owner's first sign-in (EXP-110).
func (a *App) keepKeyWithPassword(ctx context.Context, password string) {
	if a.Box == nil {
		return
	}
	var wrapped, chk []byte
	err := a.DB.W.QueryRowContext(ctx, `SELECT wrapped, key_check FROM secret_escrow WHERE id=1`).Scan(&wrapped, &chk)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		a.Log.Warn("API-key escrow not readable", "err", err.Error())
		return
	}
	if err == nil {
		key, fp, uerr := secrets.Unwrap(wrapped, password)
		switch {
		case uerr == nil && bytes.Equal(fp, a.Box.Check()):
			return // up to date
		case uerr == nil:
			// a restored database: take its key, so its API keys open again
			if err := a.Box.Adopt(key); err != nil {
				a.Log.Error("could not take over the API-key encryption key of the restored database", "err", err.Error())
				return
			}
			a.Log.Info("API keys of the restored database unlocked with the owner's password")
			a.Lookup.RefreshGuard(ctx)
			return
		default:
			// new password (reset or change): wrap the current key again.
			// If the database came from another NAS and the old password is
			// gone, its API keys cannot be opened and must be entered again.
			if !bytes.Equal(chk, a.Box.Check()) {
				a.Log.Warn("API keys of the restored database could not be unlocked with this password; enter them again in Settings > Sources")
			}
		}
	}
	w, err := a.Box.Wrap(password)
	if err != nil {
		a.Log.Error("could not wrap the API-key encryption key", "err", err.Error())
		return
	}
	if _, err := a.DB.W.ExecContext(ctx, `INSERT INTO secret_escrow (id, wrapped, key_check, updated_at) VALUES (1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET wrapped=excluded.wrapped, key_check=excluded.key_check, updated_at=excluded.updated_at`,
		w, a.Box.Check(), storage.Now(a.Clock.Now())); err != nil {
		a.Log.Error("could not store the wrapped API-key encryption key", "err", err.Error())
	}
}
