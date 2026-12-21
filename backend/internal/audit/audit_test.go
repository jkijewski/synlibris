package audit

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/storage"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

func setup(t *testing.T) (context.Context, *storage.DB, identity.Actor) {
	t.Helper()
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	ids := &identity.Service{DB: db, Clock: &clock{time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}}
	if err := ids.SetOwner(ctx, "Ada", "password1"); err != nil {
		t.Fatal(err)
	}
	us, _ := ids.ListUsers(ctx)
	return ctx, db, identity.Actor{UserID: us[0].ID, Role: identity.RoleOwner, Name: "Ada"}
}

func record(t *testing.T, ctx context.Context, db *storage.DB, at time.Time, a identity.Actor, item, op string, old, new any) {
	t.Helper()
	tx, err := db.W.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Record(ctx, tx, at, a, "item", item, item, op, old, new); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// spec: FAM-040 — every change is kept with who made it, what was before and after.
func TestHistoryKeepsWhoWhatAndBefore(t *testing.T) {
	ctx, db, ada := setup(t)
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	record(t, ctx, db, t0, ada, "i1", "create", nil, map[string]any{"title": "Solaris"})
	record(t, ctx, db, t0.Add(time.Hour), ada, "i1", "update", map[string]any{"title": "Solaris"}, map[string]any{"title": "Solaris (2021)"})
	record(t, ctx, db, t0.Add(2*time.Hour), ada, "i2", "create", nil, map[string]any{"title": "Dune"})

	h, err := ForItem(ctx, db.R, "i1", 10)
	if err != nil || len(h) != 2 {
		t.Fatalf("history of i1: %d entries, %v", len(h), err)
	}
	if h[0].Op != "update" || h[1].Op != "create" {
		t.Fatalf("not newest first: %s, %s", h[0].Op, h[1].Op)
	}
	var before, after map[string]string
	json.Unmarshal(h[0].Old, &before)
	json.Unmarshal(h[0].New, &after)
	if before["title"] != "Solaris" || after["title"] != "Solaris (2021)" || h[0].UserName != "Ada" {
		t.Fatalf("entry %+v", h[0])
	}
	if h[1].Old != nil {
		t.Fatalf("a create has no old value: %s", h[1].Old)
	}

	all, _ := Recent(ctx, db.R, 2)
	if len(all) != 2 || all[0].ItemID != "i2" {
		t.Fatalf("recent: %+v", all)
	}
	one, err := Get(ctx, db.R, h[0].Seq)
	if err != nil || one == nil || one.Op != "update" {
		t.Fatalf("get: %+v %v", one, err)
	}
	if none, err := Get(ctx, db.R, 999); none != nil || err != nil {
		t.Fatalf("missing entry: %+v %v", none, err)
	}
}

// spec: EXP-010, EXP-120 — the history leaves in an export and comes back
// with its numbers and owners.
func TestEachLoadAndClear(t *testing.T) {
	ctx, db, ada := setup(t)
	at := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	for i := range 1005 { // more than one page
		record(t, ctx, db, at.Add(time.Duration(i)*time.Second), ada, "i1", "update", nil, map[string]int{"n": i})
	}
	tx, _ := db.R.BeginTx(ctx, nil)
	var rows []storage.Row
	if err := Each(ctx, tx, func(r storage.Row) error { rows = append(rows, r); return nil }); err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	if len(rows) != 1005 {
		t.Fatalf("Each gave %d rows", len(rows))
	}

	w, _ := db.W.BeginTx(ctx, nil)
	if err := ClearTx(ctx, w); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows[:3] {
		if err := LoadTx(ctx, w, r, func(string) string { return ada.UserID }); err != nil {
			t.Fatal(err)
		}
	}
	n, _ := CountTx(ctx, w)
	if err := w.Commit(); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("after load: %d changes", n)
	}
	first, _ := Get(ctx, db.R, rows[0]["seq"].(int64))
	if first == nil || first.UserName != "Ada" {
		t.Fatalf("loaded change: %+v", first)
	}
}
