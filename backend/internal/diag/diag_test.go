package diag

import (
	"testing"
	"time"
)

func TestRecorderPrunesByCountAndAge(t *testing.T) {
	r := &Recorder{Dir: t.TempDir(), Max: 3, MaxAge: 48 * time.Hour}
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	for i := range 5 {
		if err := r.Save([]byte("jpg"), &Record{Kind: "none"}, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(r.List(100)); n != 3 {
		t.Fatalf("kept %d, want 3", n)
	}
	r.Save([]byte("jpg"), &Record{}, now.Add(72*time.Hour))
	if n := len(r.List(100)); n != 1 {
		t.Fatalf("old photos kept: %d", n)
	}
	if _, err := r.Photo("../x"); err != ErrNotFound {
		t.Fatal("bad id accepted")
	}
	if r.Clear() != 1 || len(r.List(10)) != 0 {
		t.Fatal("clear")
	}
}
