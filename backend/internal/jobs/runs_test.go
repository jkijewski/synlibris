package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

func newRuns(t *testing.T) (*Runs, *Queue) {
	t.Helper()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec(`CREATE TABLE test_run (id TEXT PRIMARY KEY, state TEXT NOT NULL, gen INTEGER NOT NULL DEFAULT 0,
		started_at TEXT NOT NULL, updated_at TEXT NOT NULL, finished_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	q := New(db, platform.SystemClock{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return &Runs{DB: db, Clock: platform.SystemClock{}, Jobs: q, Log: q.Log, Table: "test_run", Kind: "test_step", Busy: "busy", None: "none"}, q
}

func begin(t *testing.T, r *Runs) (string, error) {
	return r.Begin(context.Background(), func(tx *sql.Tx, id string, now time.Time) error {
		ts := storage.Now(now)
		_, err := tx.Exec(`INSERT INTO test_run (id, state, started_at, updated_at) VALUES (?,?,?,?)`, id, Running, ts, ts)
		return err
	})
}

func queued(t *testing.T, r *Runs) []Step {
	t.Helper()
	rows, err := r.DB.R.Query(`SELECT payload FROM platform_job WHERE kind='test_step' AND state='queued' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var p string
		rows.Scan(&p)
		var s Step
		json.Unmarshal([]byte(p), &s)
		out = append(out, s)
	}
	return out
}

func TestRunsOneAtATime(t *testing.T) {
	r, _ := newRuns(t)
	id, err := begin(t, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := begin(t, r); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("second run: %v", err)
	}
	if q := queued(t, r); len(q) != 1 || q[0].RunID != id || q[0].Gen != 0 {
		t.Fatalf("first step %+v", q)
	}
	if _, err := r.Control(context.Background(), "cancel"); err != nil {
		t.Fatal(err)
	}
	if _, err := begin(t, r); err != nil {
		t.Fatalf("after cancel: %v", err)
	}
}

func TestRunsPauseResumeKeepsOneChain(t *testing.T) {
	ctx := context.Background()
	r, _ := newRuns(t)
	id, _ := begin(t, r)
	old, _ := json.Marshal(Step{RunID: id})
	if _, err := r.Control(ctx, "pause"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.Current(ctx, old); ok {
		t.Fatal("step of a paused run would run")
	}
	if _, err := r.Control(ctx, "resume"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.Current(ctx, old); ok {
		t.Fatal("step of the old chain would run after resume")
	}
	q := queued(t, r)
	cur, _ := json.Marshal(q[len(q)-1])
	if p, ok, _ := r.Current(ctx, cur); !ok || p.Gen != 1 {
		t.Fatalf("new chain step not current: %+v %v", p, ok)
	}
	if _, err := r.Control(ctx, "resume"); err != nil {
		t.Fatal(err)
	}
	if len(queued(t, r)) != 2 {
		t.Fatal("resume of a running run queued another chain")
	}
	if err := r.Finish(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Control(ctx, "pause"); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("control without a run: %v", err)
	}
}

func TestRunsHealLostChain(t *testing.T) {
	ctx := context.Background()
	r, _ := newRuns(t)
	id, _ := begin(t, r)
	if _, state, err := r.Latest(ctx); err != nil || state != Running || len(queued(t, r)) != 1 {
		t.Fatalf("healthy run touched: %v %s", err, state)
	}
	r.DB.W.Exec(`UPDATE platform_job SET state='failed'`) // the queue gave the step up
	if gotID, _, err := r.Latest(ctx); err != nil || gotID != id {
		t.Fatal(err)
	}
	if q := queued(t, r); len(q) != 1 || q[0].Gen != 1 {
		t.Fatalf("lost chain not restarted: %+v", q)
	}
}

func TestRunsCurrentDropsBadPayload(t *testing.T) {
	r, _ := newRuns(t)
	for _, p := range []string{`nonsense`, `{}`, `{"run_id":"gone"}`} {
		if _, ok, err := r.Current(context.Background(), json.RawMessage(p)); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v", p, ok, err)
		}
	}
}
