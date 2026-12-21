package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Run states.
const (
	Running   = "running"
	Paused    = "paused"
	Cancelled = "cancelled"
	Done      = "done"
)

// Step is the payload of one step of a background run. Gen is the run's
// generation: resuming a paused run starts a new generation, so a step
// queued before the pause finds itself outdated and stops, and only one
// chain of steps goes on.
type Step struct {
	RunID string `json:"run_id"`
	Gen   int    `json:"gen"`
}

// Scheduler is the part of the queue a run uses.
type Scheduler interface {
	EnqueueAt(ctx context.Context, kind string, payload any, at time.Time) error
}

// Runs is the life cycle of an owner's slow background run (cover fetch,
// catalogue re-check): one run at a time, started, paused, resumed and
// cancelled from the web UI, worked through one step at a time as a chain of
// jobs. A module keeps its own run table with at least the columns id,
// state, gen, started_at, updated_at and finished_at, and supplies only what
// a step does.
type Runs struct {
	DB    *storage.DB
	Clock platform.Clock
	Jobs  Scheduler
	Log   *slog.Logger
	Table string // the run table; a constant of the module, never user input
	Kind  string // the job kind of a step
	// Messages for the owner.
	Busy string // a run is already going
	None string // no run is going
}

// Begin starts a run: insert writes the run's row (state Running) and
// anything that belongs to it, in the same transaction as the check that no
// other run is going, so two Start clicks make one run. The first step is
// queued at once.
func (r *Runs) Begin(ctx context.Context, insert func(tx *sql.Tx, id string, now time.Time) error) (string, error) {
	now := r.Clock.Now()
	id := platform.NewID()
	tx, err := r.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var busy int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+r.Table+` WHERE state IN ('running','paused')`).Scan(&busy); err != nil {
		return "", err
	}
	if busy > 0 {
		return "", platform.Invalid("run_active", r.Busy)
	}
	if err := insert(tx, id, now); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return id, r.Jobs.EnqueueAt(ctx, r.Kind, Step{RunID: id}, now)
}

// Latest returns the id and state of the newest run, or "" when there is
// none. A running run whose chain of steps was lost is restarted (Heal).
func (r *Runs) Latest(ctx context.Context) (id, state string, err error) {
	err = r.DB.R.QueryRowContext(ctx, `SELECT id, state FROM `+r.Table+` ORDER BY started_at DESC LIMIT 1`).Scan(&id, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	return id, state, r.Heal(ctx, id, state)
}

// Control pauses, resumes or cancels the current run and returns its id.
func (r *Runs) Control(ctx context.Context, act string) (string, error) {
	next := map[string]string{"pause": Paused, "resume": Running, "cancel": Cancelled}[act]
	if next == "" {
		return "", platform.Invalid("action", "Unknown action.")
	}
	var id, state string
	err := r.DB.R.QueryRowContext(ctx, `SELECT id, state FROM `+r.Table+` WHERE state IN ('running','paused') ORDER BY started_at DESC LIMIT 1`).Scan(&id, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", platform.NotFound(r.None)
	}
	if err != nil {
		return "", err
	}
	now := r.Clock.Now()
	var fin any
	if next == Cancelled {
		fin = storage.Now(now)
	}
	if _, err := r.DB.W.ExecContext(ctx, `UPDATE `+r.Table+` SET state=?, updated_at=?, finished_at=? WHERE id=?`, next, storage.Now(now), fin, id); err != nil {
		return "", err
	}
	if next == Running && state == Paused {
		// a step queued before the pause may still be waiting: a new
		// generation makes it stop, so only one chain of steps goes on
		if err := r.restart(ctx, id, now); err != nil {
			return "", err
		}
	}
	return id, nil
}

// Current decodes a step and reports whether it should run: its run exists,
// is running, and the step belongs to the run's current generation.
func (r *Runs) Current(ctx context.Context, payload json.RawMessage) (Step, bool, error) {
	var p Step
	if json.Unmarshal(payload, &p) != nil || p.RunID == "" {
		return p, false, nil // bad payload: drop
	}
	var state string
	var gen int
	err := r.DB.R.QueryRowContext(ctx, `SELECT state, gen FROM `+r.Table+` WHERE id=?`, p.RunID).Scan(&state, &gen)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil // gone
	}
	if err != nil {
		return p, false, err
	}
	// paused or cancelled (resume queues a new chain), or a step of an older chain
	return p, state == Running && p.Gen == gen, nil
}

// Next queues the run's next step after wait.
func (r *Runs) Next(ctx context.Context, p Step, wait time.Duration) error {
	return r.Jobs.EnqueueAt(ctx, r.Kind, p, r.Clock.Now().Add(wait))
}

// Finish marks a running run done.
func (r *Runs) Finish(ctx context.Context, id string) error {
	now := storage.Now(r.Clock.Now())
	_, err := r.DB.W.ExecContext(ctx, `UPDATE `+r.Table+` SET state='done', updated_at=?, finished_at=? WHERE id=? AND state='running'`, now, now, id)
	return err
}

// Heal restarts a running run whose chain of steps was lost (the queue gave
// a step up after its retries), so that it does not stay "running" forever.
func (r *Runs) Heal(ctx context.Context, id, state string) error {
	if state != Running {
		return nil
	}
	ok, err := HasRunStep(ctx, r.DB.R, r.Kind, id)
	if err != nil || ok {
		return err
	}
	if r.Log != nil {
		r.Log.Warn("background run had no step queued; restarted", "run", id, "kind", r.Kind)
	}
	return r.restart(ctx, id, r.Clock.Now())
}

func (r *Runs) restart(ctx context.Context, id string, now time.Time) error {
	var gen int
	if err := r.DB.W.QueryRowContext(ctx, `UPDATE `+r.Table+` SET gen=gen+1 WHERE id=? RETURNING gen`, id).Scan(&gen); err != nil {
		return err
	}
	return r.Jobs.EnqueueAt(ctx, r.Kind, Step{RunID: id, Gen: gen}, now)
}
