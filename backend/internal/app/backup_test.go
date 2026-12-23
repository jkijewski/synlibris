package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/lookup"
)

func keyState(t *testing.T, a *App, name string) lookup.SourceInfo {
	t.Helper()
	for _, s := range a.Lookup.Sources(context.Background(), true) {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no source %s", name)
	return lookup.SourceInfo{}
}

// spec: EXP-110 (API keys survive a restore on another NAS, encrypted)
func TestAPIKeysSurviveRestoreOnNewNAS(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	data, var1 := t.TempDir(), t.TempDir()
	a, err := New(ctx, Config{DataDir: data, VarDir: var1}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Identity.SetOwner(ctx, "Ada", "first password"); err != nil {
		t.Fatal(err)
	}
	if err := a.Lookup.SetCredential(ctx, "discogs", "discogs-token-1234"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Backup(ctx, "manual"); err != nil {
		t.Fatal(err)
	}
	a.Close()

	// a new NAS: the shared folder comes back from Hyper Backup, the key file does not
	var2 := t.TempDir()
	b, err := New(ctx, Config{DataDir: data, VarDir: var2}, log)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if s := keyState(t, b, "discogs"); !s.KeyUnreadable || s.Active {
		t.Fatalf("before sign-in: %+v", s)
	}
	if h := b.Health(ctx); h.Status == "ok" {
		t.Errorf("health shows no warning for an unreadable key: %+v", h.Warnings)
	}
	if _, err := b.Identity.Login(ctx, "Ada", "first password", "192.168.1.20"); err != nil {
		t.Fatal(err)
	}
	if s := keyState(t, b, "discogs"); s.KeyUnreadable || !s.KeySet {
		t.Fatalf("after sign-in: %+v", s)
	}
	k1, _ := os.ReadFile(filepath.Join(var1, "secrets.key"))
	k2, _ := os.ReadFile(filepath.Join(var2, "secrets.key"))
	if string(k1) != string(k2) {
		t.Fatal("the restored key was not written to the key file")
	}
	// a later password change keeps the escrow usable
	if err := b.Identity.SetOwner(ctx, "", "second password"); err != nil {
		t.Fatal(err)
	}
	var wrapped []byte
	b.DB.R.QueryRow(`SELECT wrapped FROM secret_escrow`).Scan(&wrapped)
	if len(wrapped) == 0 {
		t.Fatal("no escrow")
	}
}

// spec: EXP-070, NFR-090 (package backups are checked and shown in health)
func TestBackupMakesCheckedSnapshot(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := New(ctx, Config{DataDir: t.TempDir(), VarDir: t.TempDir()}, log)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p, err := a.Backup(ctx, "preupgrade")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	h := a.Health(ctx)
	if h.LastBackup == "" || h.Backup == nil || h.Backup.LastGood == nil {
		t.Fatalf("health %+v", h)
	}
}
