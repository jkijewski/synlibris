// Package storage opens the SQLite database and runs numbered, forward-only
// migrations (NFR-090, NFR-100).
package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver with FTS5
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// DB wraps one writer connection and a small read pool.
type DB struct {
	W   *sql.DB // single writer
	R   *sql.DB // readers
	tmp string  // test database folder, removed by Close
}

// Open opens (and migrates) the database at path.
func Open(ctx context.Context, path string) (*DB, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)"
	w, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	if err := migrate(ctx, w); err != nil {
		w.Close()
		return nil, err
	}
	r, err := sql.Open("sqlite", dsn+"&_pragma=query_only(ON)")
	if err != nil {
		w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(4)
	return &DB{W: w, R: r}, nil
}

// OpenTemp opens a private, throwaway database (tests: storagetest.Open). It is a file in
// a temporary folder (removed by Close), opened exactly like the real one,
// with the single writer and the separate read-only pool, so tests see what
// the server sees (a reader does not see a write transaction that has not
// committed yet).
func OpenTemp(ctx context.Context) (*DB, error) {
	dir, err := os.MkdirTemp("", "synlibris-test-")
	if err != nil {
		return nil, err
	}
	d, err := Open(ctx, filepath.Join(dir, "test.db"))
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	d.tmp = dir
	return d, nil
}

// Close optimises and closes both pools.
func (d *DB) Close() error {
	if _, err := d.W.Exec("PRAGMA optimize"); err != nil {
		slog.Warn("PRAGMA optimize failed", "err", err.Error())
	}
	if d.R != d.W {
		d.R.Close()
	}
	err := d.W.Close()
	if d.tmp != "" {
		os.RemoveAll(d.tmp)
	}
	return err
}

// Known returns the highest schema version this binary knows.
func Known() int {
	m, _ := migrations()
	if len(m) == 0 {
		return 0
	}
	return m[len(m)-1].version
}

type migration struct {
	version int
	sql     string
}

func migrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		n, err := strconv.Atoi(strings.SplitN(e.Name(), "_", 2)[0])
		if err != nil {
			return nil, fmt.Errorf("bad migration name %s", e.Name())
		}
		b, err := migrationFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, migration{n, string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// ErrNewerSchema is returned when the database was written by a newer version.
type ErrNewerSchema struct{ DB, Known int }

func (e ErrNewerSchema) Error() string {
	return fmt.Sprintf("database schema %d is newer than this version of SynLibris knows (%d); install the newer package", e.DB, e.Known)
}

func migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	var cur int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&cur); err != nil {
		return err
	}
	ms, err := migrations()
	if err != nil {
		return err
	}
	if known := ms[len(ms)-1].version; cur > known {
		return ErrNewerSchema{cur, known}
	}
	for _, m := range ms {
		if m.version <= cur {
			continue
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version VALUES (?, ?)`, m.version, time.Now().UTC().Format(time.RFC3339)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Backup writes a consistent copy of the database to path (VACUUM INTO).
func (d *DB) Backup(ctx context.Context, path string) error {
	_, err := d.W.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

// Now formats t as the stored timestamp format.
func Now(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
