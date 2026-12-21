package jobs

import (
	"context"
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

func TestQueueRunsAndRetries(t *testing.T) {
	db, _ := storagetest.Open(t)
	q := New(db, platform.SystemClock{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := make(chan string, 2)
	fail := true
	q.Handlers["x"] = func(ctx context.Context, p json.RawMessage) error {
		var s string
		json.Unmarshal(p, &s)
		if s == "retry" && fail {
			fail = false
			return errors.New("boom")
		}
		done <- s
		return nil
	}
	ctx := t.Context()
	go q.Run(ctx)
	q.Enqueue(ctx, "x", "hello")
	select {
	case s := <-done:
		if s != "hello" {
			t.Fatal(s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("job not run")
	}
	q.Enqueue(ctx, "x", "retry")
	time.Sleep(200 * time.Millisecond)
	var after string
	db.R.QueryRow(`SELECT run_after FROM platform_job`).Scan(&after)
	if after == "" {
		t.Fatal("failed job not rescheduled")
	}
}

func TestPanickingJobFailsAttemptNotServer(t *testing.T) {
	db, _ := storagetest.Open(t)
	q := New(db, platform.SystemClock{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	q.Handlers["bad"] = func(ctx context.Context, p json.RawMessage) error { panic("odd record") }
	ctx := context.Background()
	if err := q.Enqueue(ctx, "bad", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := q.runDue(ctx); err != nil {
		t.Fatal(err)
	}
	var state, last string
	var attempts int
	db.R.QueryRow(`SELECT state, attempts, last_error FROM platform_job`).Scan(&state, &attempts, &last)
	if state != "queued" || attempts != 1 || last != "job panicked: odd record" {
		t.Fatalf("state=%s attempts=%d last=%q", state, attempts, last)
	}
}

func TestInterruptedJobGivenUpAfterAttempts(t *testing.T) {
	db, _ := storagetest.Open(t)
	q := New(db, platform.SystemClock{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := storage.Now(time.Now())
	db.W.Exec(`INSERT INTO platform_job (kind, payload, state, attempts, run_after, created_at) VALUES ('x','1','running',5,?,?), ('x','2','running',1,?,?)`, now, now, now, now)
	q.recoverInterrupted(context.Background())
	var failed, queued int
	db.R.QueryRow(`SELECT COALESCE(SUM(state='failed'),0), COALESCE(SUM(state='queued'),0) FROM platform_job`).Scan(&failed, &queued)
	if failed != 1 || queued != 1 {
		t.Fatalf("failed=%d queued=%d", failed, queued)
	}
}

// A background job waits while a prompt job is due, whatever the order.
func TestPromptJobsFirst(t *testing.T) {
	db, _ := storagetest.Open(t)
	q := New(db, platform.SystemClock{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var order []string
	h := func(kind string) Handler {
		return func(ctx context.Context, p json.RawMessage) error { order = append(order, kind); return nil }
	}
	q.Register("slow", Background, h("slow"))
	q.Register("now", Prompt, h("now"))
	ctx := context.Background()
	q.Enqueue(ctx, "slow", 1)
	q.Enqueue(ctx, "slow", 2)
	q.Enqueue(ctx, "now", 3)
	if _, err := q.runDue(ctx); err != nil {
		t.Fatal(err)
	}
	if len(order) != 3 || order[0] != "now" {
		t.Fatalf("order %v", order)
	}
}
