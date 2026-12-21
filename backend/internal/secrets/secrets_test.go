package secrets

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeyFileAndSealing(t *testing.T) { // LKP-070: keys sealed at rest, only a hint shown
	p := filepath.Join(t.TempDir(), "secrets.key")
	b, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().Perm() != 0o600 || fi.Size() != 32 {
		t.Fatalf("key file: %v %v", fi.Mode(), err)
	}
	sealed, err := b.Seal("discogs-token-value")
	if err != nil {
		t.Fatal(err)
	}
	if string(sealed) == "discogs-token-value" {
		t.Fatal("not sealed")
	}
	b2, _ := Load(p) // same key after a restart
	if got, err := b2.Open(sealed); err != nil || got != "discogs-token-value" {
		t.Fatalf("open: %q %v", got, err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := b2.Open(sealed); err == nil {
		t.Fatal("tampered secret opened")
	}
	if h := Hint("discogs-token-value"); h != "…alue" {
		t.Errorf("hint %q", h)
	}
}

// spec: EXP-110 (the key travels wrapped with the owner's password)
func TestWrapUnwrapAdopt(t *testing.T) {
	dir := t.TempDir()
	a, _ := Load(filepath.Join(dir, "a.key"))
	sealed, _ := a.Seal("tmdb-key")
	w, err := a.Wrap("owner password")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Unwrap(w, "wrong password"); err == nil {
		t.Fatal("unwrapped with a wrong password")
	}
	key, fp, err := Unwrap(w, "owner password")
	if err != nil || string(fp) != string(a.Check()) {
		t.Fatalf("unwrap: %v", err)
	}
	bPath := filepath.Join(dir, "b.key")
	b, _ := Load(bPath) // another NAS: another key
	if _, err := b.Open(sealed); err == nil {
		t.Fatal("other key opened the secret")
	}
	if err := b.Adopt(key); err != nil {
		t.Fatal(err)
	}
	if got, err := b.Open(sealed); err != nil || got != "tmdb-key" {
		t.Fatalf("after adopt: %q %v", got, err)
	}
	b2, _ := Load(bPath) // the adopted key was written to the key file
	if got, err := b2.Open(sealed); err != nil || got != "tmdb-key" {
		t.Fatalf("after restart: %q %v", got, err)
	}
	if fi, _ := os.Stat(bPath); fi.Mode().Perm() != 0o600 {
		t.Errorf("key file mode %v", fi.Mode())
	}
}
