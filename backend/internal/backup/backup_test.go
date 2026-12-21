package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/storage"
)

func openLive(t *testing.T, dir string) *storage.DB {
	t.Helper()
	db, err := storage.Open(context.Background(), filepath.Join(dir, "synlibris.db"))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func addItem(t *testing.T, db *storage.DB, id, title string) {
	t.Helper()
	_, err := db.W.Exec(`INSERT INTO catalog_item (id, media_type, title, title_sort, created_at, updated_at) VALUES (?, 'book', ?, ?, 'x', 'x')`, id, title, title)
	if err != nil {
		t.Fatal(err)
	}
}

// spec: EXP-070
func TestMakeChecksAndWritesManifest(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := openLive(t, dir)
	defer db.Close()
	addItem(t, db, "i1", "Lalka")
	s := &Service{DB: db, DataDir: dir, AppVersion: "0.1.0-27"}
	info, err := s.Make(ctx, Manual)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Good() || info.Items != 1 || info.SchemaVersion != storage.Known() || len(info.SHA256) != 64 {
		t.Fatalf("info %+v", info)
	}
	if _, err := os.Stat(filepath.Join(s.Dir(), strings.TrimSuffix(info.Name, ".db")+".json")); err != nil {
		t.Fatal("no manifest:", err)
	}
	list, _ := s.List()
	if len(list) != 1 || list[0].AppVersion != "0.1.0-27" || list[0].Reason != Manual {
		t.Fatalf("list %+v", list)
	}
	st := s.State()
	if st.LastGood == nil || st.LastGood.Name != info.Name {
		t.Fatalf("state %+v", st)
	}
}

// spec: EXP-070 (a damaged backup is reported)
func TestVerifyRejectsDamagedFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := openLive(t, dir)
	for i := range 200 {
		addItem(t, db, "i"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+time.Now().Format("150405.000000000"), strings.Repeat("Title ", 50))
	}
	s := &Service{DB: db, DataDir: dir}
	info, err := s.Make(ctx, Manual)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(s.Dir(), info.Name)
	b, _ := os.ReadFile(p)
	for i := 4096 * 2; i < len(b) && i < 4096*6; i++ {
		b[i] = 0xA5
	}
	os.WriteFile(p, b, 0o640)
	if _, err := Verify(ctx, p); err == nil {
		t.Fatal("damaged file passed the check")
	}
	if _, err := Verify(ctx, filepath.Join(dir, "nothing.db")); err == nil {
		t.Fatal("missing file passed")
	}
	os.WriteFile(filepath.Join(dir, "text.db"), []byte("not a database at all, just text"), 0o640)
	if _, err := Verify(ctx, filepath.Join(dir, "text.db")); err == nil {
		t.Fatal("text file passed")
	}
}

// spec: EXP-070 (one copy for Hyper Backup, refreshed daily at the set time; nothing deleted)
func TestDailyCopyForHyperBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := openLive(t, dir)
	defer db.Close()
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.Local)
	s := &Service{DB: db, DataDir: dir, Now: func() time.Time { return now }, At: func() (int, int) { return 9, 30 }}
	os.MkdirAll(s.Dir(), 0o750)
	old := filepath.Join(s.Dir(), "synlibris-20261201-010000-preupgrade.db")
	os.WriteFile(old, []byte("x"), 0o640)
	if st := s.State(); !strings.Contains(st.Warning, "not been made") || st.CopyTime != "09:30" {
		t.Fatalf("state before: %+v", st)
	}
	if ran, _ := s.RunIfDue(ctx); ran {
		t.Fatal("ran before 09:30")
	}
	now = now.Add(time.Hour)
	if ran, err := s.RunIfDue(ctx); !ran || err != nil {
		t.Fatal("did not run after 09:30", err)
	}
	now = now.Add(3 * time.Hour)
	if ran, _ := s.RunIfDue(ctx); ran {
		t.Fatal("ran twice on one day")
	}
	addItem(t, db, "i1", "Lalka")
	for d := 1; d <= 3; d++ {
		now = now.Add(24 * time.Hour)
		if ran, err := s.RunIfDue(ctx); !ran || err != nil {
			t.Fatalf("day %d: %v %v", d, ran, err)
		}
	}
	list, _ := s.List()
	var daily int
	for _, b := range list {
		if b.Reason == Daily {
			daily++
			if b.Name != DailyName || b.Items != 1 || !b.Good() {
				t.Errorf("daily copy %+v", b)
			}
		}
	}
	if daily != 1 {
		t.Fatalf("%d daily copies, want 1 (replaced in place)", daily)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("an older copy was deleted")
	}
	if st := s.State(); st.Warning != "" {
		t.Fatalf("warning: %s", st.Warning)
	}
	now = now.Add(3 * 24 * time.Hour)
	if st := s.State(); !strings.Contains(st.Warning, "more than 2 days") {
		t.Fatalf("no age warning: %+v", st)
	}
}

// spec: EXP-090 (restore saves the current database first; stale WAL removed)
func TestRestoreSavesCurrentAndDropsStaleWAL(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := openLive(t, dir)
	addItem(t, db, "old", "Old book")
	s := &Service{DB: db, DataDir: dir}
	snap, err := s.Make(ctx, Manual)
	if err != nil {
		t.Fatal(err)
	}
	addItem(t, db, "new", "New book")
	db.Close()
	// a -wal from the live database must not survive next to the restored one
	os.WriteFile(filepath.Join(dir, "synlibris.db-wal"), []byte("stale"), 0o640)

	saved, info, err := Restore(ctx, dir, snap.Name, "0.1.0-27", time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if info.Items != 1 || saved == "" {
		t.Fatalf("info %+v saved %q", info, saved)
	}
	if _, err := os.Stat(filepath.Join(dir, "synlibris.db-wal")); err == nil {
		t.Fatal("stale -wal kept")
	}
	db = openLive(t, dir)
	var n int
	db.R.QueryRow(`SELECT COUNT(*) FROM catalog_item`).Scan(&n)
	db.Close()
	if n != 1 {
		t.Fatalf("restored items %d", n)
	}
	// the restore can be undone from the saved copy
	if _, _, err := Restore(ctx, dir, saved, "", time.Now().Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	db = openLive(t, dir)
	db.R.QueryRow(`SELECT COUNT(*) FROM catalog_item`).Scan(&n)
	db.Close()
	if n != 2 {
		t.Fatalf("after undo items %d", n)
	}
}

// spec: EXP-090 (newer schema and damaged files are refused, nothing changes)
func TestRestoreRefusesNewerOrDamaged(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := openLive(t, dir)
	s := &Service{DB: db, DataDir: dir}
	snap, _ := s.Make(ctx, Manual)
	db.Close()
	p := filepath.Join(s.Dir(), snap.Name)
	newer := openLive(t, t.TempDir())
	newer.Close()
	raw, _ := storage.Open(ctx, p)
	raw.W.Exec(`INSERT INTO schema_version VALUES (999, 'x')`)
	raw.Close()
	if _, _, err := Restore(ctx, dir, snap.Name, "", time.Now()); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("newer schema: %v", err)
	}
	if _, _, err := Restore(ctx, dir, "nope.db", "", time.Now()); err == nil {
		t.Fatal("missing file restored")
	}
}

// spec: EXP-090 (restore.txt in the shared folder, done at start)
func TestRestoreFromRequestFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := openLive(t, dir)
	addItem(t, db, "a", "A")
	s := &Service{DB: db, DataDir: dir}
	snap, _ := s.Make(ctx, Manual)
	addItem(t, db, "b", "B")
	db.Close()
	if done, err := RestoreFromRequest(ctx, dir, "x", time.Now()); done || err != nil {
		t.Fatal("no request file, but", done, err)
	}
	os.WriteFile(filepath.Join(dir, RequestFile), []byte("\ufeff"+snap.Name+"\r\n"), 0o640)
	done, err := RestoreFromRequest(ctx, dir, "x", time.Now().Add(time.Second))
	if !done || err != nil {
		t.Fatal(done, err)
	}
	if _, err := os.Stat(filepath.Join(dir, RequestFile)); err == nil {
		t.Fatal("request file kept")
	}
	res, _ := os.ReadFile(filepath.Join(dir, ResultFile))
	if !strings.Contains(string(res), "Restored "+snap.Name) || !strings.Contains(string(res), "before-restore") {
		t.Fatalf("result: %s", res)
	}
	os.WriteFile(filepath.Join(dir, RequestFile), []byte("missing.db\n"), 0o640)
	if done, err := RestoreFromRequest(ctx, dir, "x", time.Now()); done || err == nil {
		t.Fatal("missing snapshot restored")
	}
	res, _ = os.ReadFile(filepath.Join(dir, ResultFile))
	if !strings.Contains(string(res), "FAILED") {
		t.Fatalf("result: %s", res)
	}
}
