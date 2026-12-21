package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

// spec: NFR-200 (no debug photos stay on the NAS after moving to a release build)
func TestReleaseBuildRemovesDebugPhotos(t *testing.T) {
	data := t.TempDir()
	cfg := Config{DataDir: data, VarDir: t.TempDir()}
	if err := os.MkdirAll(cfg.DebugDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.DebugDir(), "x.jpg"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := New(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.Settings.DebugAllowed {
		t.Fatal("a plain build must not offer debug mode")
	}
	if _, err := os.Stat(cfg.DebugDir()); !os.IsNotExist(err) {
		t.Fatalf("debug-photos still there: %v", err)
	}
}
