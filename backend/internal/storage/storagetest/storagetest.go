// Package storagetest opens throwaway databases for tests.
package storagetest

import (
	"context"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Open opens a migrated test database with the real writer and read pool,
// removed when the test ends.
func Open(t testing.TB) (*storage.DB, error) {
	t.Helper()
	db, err := storage.OpenTemp(context.Background())
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { db.Close() })
	return db, nil
}
