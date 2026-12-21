// Package jobs is a small background queue stored in SQLite. Jobs are written
// in the same transaction as the change that needs them (outbox), run by one
// worker, retried with back-off, and the worker sleeps until work is queued
// (no polling, NFR-100). Jobs of a background kind (the owner's slow runs)
// wait while a job of any other kind is due.
package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Handler runs one job.
type Handler func(ctx context.Context, payload json.RawMessage) error

// Priorities: lower runs first.
const (
	Prompt     = 0 // follow-ups of what someone just did
	Background = 1 // the owner's slow runs and import lookups
)

// Queue holds handlers and the wake-up channel.
type Queue struct {
	DB       *storage.DB
	Clock    platform.Clock
	Log      *slog.Logger
	Handlers map[string]Handler
	priority map[string]int
	wake     chan struct{}
}

// Register sets the handler of a job kind and its priority (Prompt or
// Background).
func (q *Queue) Register(kind string, priority int, h Handler) {
	q.Handlers[kind] = h
	q.priority[kind] = priority
}

// New creates a queue.
func New(db *storage.DB, clock platform.Clock, log *slog.Logger) *Queue {
	return &Queue{DB: db, Clock: clock, Log: log, Handlers: map[string]Handler{}, priority: map[string]int{}, wake: make(chan struct{}, 1)}
}

// EnqueueTx adds a job inside the caller's transaction.
func (q *Queue) EnqueueTx(ctx context.Context, tx *sql.Tx, kind string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now := storage.Now(q.Clock.Now())
	_, err = tx.ExecContext(ctx, `INSERT INTO platform_job (kind, payload, priority, run_after, created_at) VALUES (?,?,?,?,?)`, kind, string(b), q.priority[kind], now, now)
	return err
}

// Enqueue adds a job outside a transaction and wakes the worker.
func (q *Queue) Enqueue(ctx context.Context, kind string, payload any) error {
	return q.EnqueueAt(ctx, kind, payload, q.Clock.Now())
}

// EnqueueAt adds a job that runs no earlier than at, and wakes the worker so
// it can set its timer.
func (q *Queue) EnqueueAt(ctx context.Context, kind string, payload any, at time.Time) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now := storage.Now(q.Clock.Now())
	if _, err := q.DB.W.ExecContext(ctx, `INSERT INTO platform_job (kind, payload, priority, run_after, created_at) VALUES (?,?,?,?,?)`, kind, string(b), q.priority[kind], storage.Now(at), now); err != nil {
		return err
	}
	q.Wake()
	return nil
}

// DropQueuedTx deletes, in the caller's transaction, the queued jobs of a
// kind whose payload field (a constant of the caller) has the value.
func (q *Queue) DropQueuedTx(ctx context.Context, tx *sql.Tx, kind, field, value string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM platform_job WHERE kind=? AND state='queued' AND json_extract(payload, '$.' || ?)=?`, kind, field, value)
	return err
}

// Wake tells the worker that work may be waiting (call after commit).
func (q *Queue) Wake() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Pending counts queued jobs (health).
func (q *Queue) Pending(ctx context.Context) (queued, failed int) {
	_ = q.DB.R.QueryRowContext(ctx, `SELECT COALESCE(SUM(state='queued'),0), COALESCE(SUM(state='failed'),0) FROM platform_job`).Scan(&queued, &failed)
	return
}

// Run processes jobs until ctx ends.
func (q *Queue) Run(ctx context.Context) {
	q.recoverInterrupted(ctx)
	for {
		next, err := q.runDue(ctx)
		if err != nil && ctx.Err() == nil {
			q.Log.Error("job queue", "err", err)
		}
		var timer <-chan time.Time
		if !next.IsZero() {
			d := max(time.Until(next), 0)
			timer = time.After(d)
		}
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		case <-timer:
		}
	}
}

// recoverInterrupted handles jobs still "running": they were cut off by a stop
// or a crash. A job that has used its attempts is given up, so a job that
// brings the process down cannot do so for ever; the others run again.
func (q *Queue) recoverInterrupted(ctx context.Context) {
	q.exec(ctx, "give up interrupted jobs", `UPDATE platform_job SET state='failed', last_error='interrupted too often' WHERE state='running' AND attempts >= ?`, maxAttempts)
	q.exec(ctx, "requeue interrupted jobs", `UPDATE platform_job SET state='queued' WHERE state='running'`)
}

// runDue runs every due job; it returns when the next delayed job is due.
func (q *Queue) runDue(ctx context.Context) (time.Time, error) {
	for ctx.Err() == nil {
		now := q.Clock.Now()
		var id int64
		var kind, payload string
		var attempts int
		err := q.DB.W.QueryRowContext(ctx, `SELECT id, kind, payload, attempts FROM platform_job WHERE state='queued' AND run_after <= ? ORDER BY priority, id LIMIT 1`,
			storage.Now(now)).Scan(&id, &kind, &payload, &attempts)
		if err == sql.ErrNoRows {
			var next sql.NullString
			_ = q.DB.W.QueryRowContext(ctx, `SELECT MIN(run_after) FROM platform_job WHERE state='queued'`).Scan(&next)
			if next.Valid {
				t, _ := time.Parse(time.RFC3339Nano, next.String)
				return t, nil
			}
			return time.Time{}, nil
		}
		if err != nil {
			return time.Time{}, err
		}
		if _, err := q.DB.W.ExecContext(ctx, `UPDATE platform_job SET state='running', attempts=attempts+1 WHERE id=?`, id); err != nil {
			return time.Time{}, err
		}
		jerr := q.runOne(ctx, kind, json.RawMessage(payload))
		switch {
		case jerr == nil:
			q.exec(ctx, "finish job", `DELETE FROM platform_job WHERE id=?`, id)
		case attempts+1 >= maxAttempts:
			q.Log.Warn("job failed", "kind", kind, "id", id, "err", jerr.Error())
			q.exec(ctx, "fail job", `UPDATE platform_job SET state='failed', last_error=? WHERE id=?`, jerr.Error(), id)
		default:
			backoff := time.Duration(1<<attempts) * time.Minute
			q.exec(ctx, "retry job", `UPDATE platform_job SET state='queued', last_error=?, run_after=? WHERE id=?`, jerr.Error(), storage.Now(now.Add(backoff)), id)
		}
	}
	return time.Time{}, ctx.Err()
}

// maxAttempts is how often a job runs before it is given up.
const maxAttempts = 5

// runOne runs a job's handler with a time limit. A panic in the handler (say,
// on an odd catalogue answer) fails that attempt instead of stopping the
// server.
func (q *Queue) runOne(ctx context.Context, kind string, payload json.RawMessage) (err error) {
	h := q.Handlers[kind]
	if h == nil {
		return errUnknown(kind)
	}
	defer func() {
		if p := recover(); p != nil {
			q.Log.Error("job panicked", "kind", kind, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			err = fmt.Errorf("job panicked: %v", p)
		}
	}()
	jctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return h(jctx, payload)
}

// exec runs a queue bookkeeping statement and logs a failure; the queue goes
// on, and the job is looked at again on the next pass.
func (q *Queue) exec(ctx context.Context, what, query string, args ...any) {
	if _, err := q.DB.W.ExecContext(ctx, query, args...); err != nil && ctx.Err() == nil {
		q.Log.Error("job queue: "+what, "err", err.Error())
	}
}

type errUnknown string

func (e errUnknown) Error() string { return "unknown job kind " + string(e) }

// HasRunStep reports whether a queued or running job of kind belongs to the
// background run runID (payload {"run_id": …}). Runs use it to notice that
// their chain of steps was lost (a step given up after its retries).
func HasRunStep(ctx context.Context, db *sql.DB, kind, runID string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM platform_job WHERE kind=? AND state IN ('queued','running') AND json_extract(payload,'$.run_id')=?`,
		kind, runID).Scan(&n)
	return n > 0, err
}

// DropKindsTx deletes, in the caller's transaction, every queued job of the
// given kinds ("Clear all data": nothing left for them to work on).
func (q *Queue) DropKindsTx(ctx context.Context, tx *sql.Tx, kinds ...string) error {
	for _, k := range kinds {
		if _, err := tx.ExecContext(ctx, `DELETE FROM platform_job WHERE kind=? AND state='queued'`, k); err != nil {
			return err
		}
	}
	return nil
}
