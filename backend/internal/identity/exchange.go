package identity

import (
	"context"
	"database/sql"

	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// The family's accounts in the open export (EXP-010): who added, lent,
// marked or wished what. Passwords, sessions and paired phones are never
// exported; a phone is paired again after a move.

var familyColumns = []string{"id", "role", "name", "email", "phone", "created_at", "updated_at", "deleted_at"}

// FamilyTx lists every account, removed ones included (history names them).
func (s *Service) FamilyTx(ctx context.Context, q storage.Queryer) ([]storage.Row, error) {
	return storage.Rows(ctx, q, storage.Kinds{}, `SELECT id, role, name, email, phone, created_at, updated_at, deleted_at
		FROM identity_user ORDER BY role='owner' DESC, created_at, id`)
}

// AdoptFamilyTx makes the accounts of an export known on this NAS and
// returns how to map their ids: the export's owner becomes this NAS's owner;
// a family member keeps their id (an account with that id is kept as it
// is, otherwise it is created without phones). Removed accounts come back
// removed, so the history can still name them.
func (s *Service) AdoptFamilyTx(ctx context.Context, tx *sql.Tx, family []storage.Row) (func(string) string, error) {
	var owner string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM identity_user WHERE role='owner' AND deleted_at IS NULL`).Scan(&owner); err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, u := range family {
		id := storage.Str(u, "id")
		if id == "" {
			continue
		}
		if storage.Str(u, "role") == RoleOwner && storage.Str(u, "deleted_at") == "" {
			m[id] = owner
			continue
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM identity_user WHERE id=?`, id).Scan(&n); err != nil {
			return nil, err
		}
		m[id] = id
		if n > 0 {
			continue
		}
		u["role"] = RoleMember // one owner only; guests no longer exist
		if storage.Str(u, "name") == "" {
			u["name"] = "removed account"
		}
		if storage.Str(u, "updated_at") == "" {
			u["updated_at"] = storage.Str(u, "created_at")
		}
		if err := storage.Insert(ctx, tx, "INSERT INTO identity_user", familyColumns, u); err != nil {
			return nil, err
		}
	}
	return func(id string) string {
		if v, ok := m[id]; ok {
			return v
		}
		return id
	}, nil
}
