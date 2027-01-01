package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// spec: LEND-020, NFR-070 (migration 0018 cleans what earlier versions left)
func TestMigrationForgetsNamesAndKeys(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "x.db")
	d, err := Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO lend_friend (id, name, name_folded, created_at, updated_at) VALUES ('here','Anna','anna','t','t')`,
		`INSERT INTO lend_friend (id, created_at, updated_at, deleted_at) VALUES ('gone','t','t','t')`,
		`INSERT INTO audit_change (entity, entity_id, op, new_json, changed_at) VALUES ('friend','here','create','{"name":"Anna"}','t'), ('friend','gone','create','{"name":"Jan","import":"b"}','t'), ('friend','gone','delete',NULL,'t')`,
		`INSERT INTO lookup_source_state (source, last_test_at, last_test_result) VALUES ('tmdb','t','Could not reach x (Get "https://x/?api_key=abc'), ('bn','t','Connected.')`,
		`DELETE FROM schema_version WHERE version >= 18`,
	} {
		if _, err := d.W.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	d.Close()
	if d, err = Open(ctx, p); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var all string
	if err := d.R.QueryRowContext(ctx, `SELECT group_concat(COALESCE(new_json,'-'), ' ') FROM audit_change`).Scan(&all); err != nil || all != `{"name":"Anna"} {"import":"b"} -` {
		t.Errorf("history %q %v", all, err)
	}
	var r sql.NullString
	if err := d.R.QueryRowContext(ctx, `SELECT group_concat(last_test_result) FROM lookup_source_state`).Scan(&r); err != nil || strings.Contains(r.String, "key") || r.String != "Connected." {
		t.Errorf("test results %q %v", r.String, err)
	}
}
