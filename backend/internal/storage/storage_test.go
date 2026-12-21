package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// spec: NFR-090, NFR-100
func TestOpenMigratesAndRefusesNewerSchema(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "s.db")
	db, err := Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	var mode string
	db.W.QueryRow("PRAGMA journal_mode").Scan(&mode)
	if mode != "wal" {
		t.Errorf("journal_mode=%s", mode)
	}
	var fk int
	db.W.QueryRow("PRAGMA foreign_keys").Scan(&fk)
	if fk != 1 {
		t.Error("foreign keys off")
	}
	db.W.Exec(`INSERT INTO schema_version VALUES (999, 'x')`)
	db.Close()
	_, err = Open(ctx, p)
	if _, ok := errors.AsType[ErrNewerSchema](err); !ok {
		t.Fatalf("want ErrNewerSchema, got %v", err)
	}
}

// Migration 0011 removes guest accounts (FAM-030/FAM-060 withdrawn): phones
// unpaired, name and contact details gone, no guest role left.
func TestMigrationRemovesGuests(t *testing.T) {
	ctx := context.Background()
	db, err := OpenTemp(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`INSERT INTO identity_user (id, role, name, email, created_at, updated_at) VALUES ('g', 'guest', 'Ola', 'ola@example.org', 'x', 'x')`,
		`INSERT INTO identity_user (id, role, name, created_at, updated_at) VALUES ('m', 'member', 'Anna', 'x', 'x')`,
		`INSERT INTO identity_device (id, user_id, name, token_hash, paired_at) VALUES ('d1', 'g', 'p', 'h1', 'x'), ('d2', 'm', 'p', 'h2', 'x')`,
	} {
		if _, err := db.W.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	sqlText, err := migrationFS.ReadFile("migrations/0011_no_guests.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.ExecContext(ctx, string(sqlText)); err != nil {
		t.Fatal(err)
	}
	var guests, devices int
	var name string
	var email, deleted any
	db.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM identity_user WHERE role='guest'`).Scan(&guests)
	db.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM identity_device`).Scan(&devices)
	db.R.QueryRowContext(ctx, `SELECT name, email, deleted_at FROM identity_user WHERE id='g'`).Scan(&name, &email, &deleted)
	if guests != 0 || devices != 1 || name == "Ola" || email != nil || deleted == nil {
		t.Fatalf("guests %d devices %d name %q email %v deleted %v", guests, devices, name, email, deleted)
	}
}
