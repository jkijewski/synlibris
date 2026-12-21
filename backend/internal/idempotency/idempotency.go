// Package idempotency remembers the answer to a create request sent with an
// Idempotency-Key header (NFR-130), so a phone that retries after a lost
// answer gets the same item instead of a second one. It owns the
// platform_idempotency table (ADR 0005).
package idempotency

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Keep is how long an answer is remembered.
const Keep = 7 * 24 * time.Hour

// MaxKey is the longest key accepted.
const MaxKey = 200

// Store keeps answers per key and user.
type Store struct {
	DB    *storage.DB
	Clock platform.Clock
}

// Answer is a remembered response.
type Answer struct {
	Status int
	Body   []byte
}

// Find returns the remembered answer, or ok=false.
func (s *Store) Find(ctx context.Context, key, userID string) (Answer, bool, error) {
	var a Answer
	err := s.DB.R.QueryRowContext(ctx, `SELECT status, body FROM platform_idempotency WHERE key=? AND user_id=?`, key, userID).Scan(&a.Status, &a.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return Answer{}, false, nil
	}
	if err != nil {
		return Answer{}, false, err
	}
	return a, true, nil
}

// Remember stores an answer and forgets answers older than Keep. A failure
// is logged, not returned: the item itself was already created.
func (s *Store) Remember(ctx context.Context, key, userID string, a Answer) {
	now := s.Clock.Now()
	_, err := s.DB.W.ExecContext(ctx, `INSERT OR IGNORE INTO platform_idempotency VALUES (?,?,?,?,?)`, key, userID, a.Status, a.Body, storage.Now(now))
	platform.BestEffort("remember idempotent answer", err)
	_, err = s.DB.W.ExecContext(ctx, `DELETE FROM platform_idempotency WHERE created_at < ?`, storage.Now(now.Add(-Keep)))
	platform.BestEffort("forget old idempotent answers", err)
}
