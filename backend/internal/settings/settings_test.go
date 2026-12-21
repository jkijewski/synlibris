package settings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

func TestConnectionValidation(t *testing.T) { // ACC-090, APP-015
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Store{DB: db}
	if c := s.Connection(ctx); c.LocalPort != 9443 || c.LocalAddress != "" || c.RemoteAddress != "" {
		t.Fatalf("defaults: %+v", c)
	}
	fp := strings.TrimSuffix(strings.Repeat("ab:", 32), ":")
	ok := `{"local_address":"192.168.1.10","local_port":9443,"remote_address":"https://library.example.com/","remote_port":9443,"share_port":8443,"shares_enabled":false,"cert_fingerprint":"` + fp + `"}`
	if _, err := s.Put(ctx, "connection", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	c := s.Connection(ctx)
	if c.LocalAddress != "https://192.168.1.10" || c.RemoteAddress != "https://library.example.com" || c.CertFingerprint != strings.ToUpper(fp) {
		t.Fatalf("not normalised: %+v", c)
	}
	if c.LocalURL() != "https://192.168.1.10:9443" || c.RemoteURL() != "https://library.example.com:9443" {
		t.Fatalf("urls: %s %s", c.LocalURL(), c.RemoteURL())
	}
	for name, body := range map[string]string{
		"dsm port":    `{"local_address":"a.example","local_port":5001,"remote_port":9443,"share_port":8443}`,
		"remote 5000": `{"local_address":"a.example","local_port":9443,"remote_port":5000,"share_port":8443}`,
		"share 5000":  `{"local_address":"a.example","local_port":9443,"remote_port":9443,"share_port":5000}`,
		"http":        `{"local_address":"http://a.example","local_port":9443,"remote_port":9443,"share_port":8443}`,
		"with port":   `{"local_address":"https://a.example:443","local_port":9443,"remote_port":9443,"share_port":8443}`,
		"same ports":  `{"local_address":"a.example","local_port":8443,"remote_port":9443,"share_port":8443}`,
		"remote only": `{"remote_address":"a.example","local_port":9443,"remote_port":9443,"share_port":8443}`,
		"bad fp":      `{"local_address":"a.example","local_port":9443,"remote_port":9443,"share_port":8443,"cert_fingerprint":"AB:CD"}`,
		"unknown key": `{"local_address":"a.example","local_port":9443,"remote_port":9443,"share_port":8443,"x":1}`,
	} {
		if _, err := s.Put(ctx, "connection", []byte(body)); !errors.Is(err, platform.ErrInvalid) {
			t.Errorf("%s: want invalid, got %v", name, err)
		}
	}
	if _, err := s.Put(ctx, "nope", []byte(`{}`)); !errors.Is(err, platform.ErrNotFound) {
		t.Errorf("unknown section: %v", err)
	}
}

func TestConnectionFromVersion1(t *testing.T) {
	ctx := context.Background()
	db, _ := storagetest.Open(t)
	defer db.Close()
	s := &Store{DB: db}
	if _, err := db.W.ExecContext(ctx, `INSERT INTO platform_settings VALUES ('connection', '{"app_address":"https://203.0.113.10","app_port":9443,"share_port":8443}')`); err != nil {
		t.Fatal(err)
	}
	c := s.Connection(ctx)
	if c.RemoteAddress != "https://203.0.113.10" || c.RemotePort != 9443 || c.LocalAddress != "" {
		t.Fatalf("old single address not kept as remote: %+v", c)
	}
}

func TestOfflineAndRegion(t *testing.T) { // LKP-020
	ctx := context.Background()
	db, _ := storagetest.Open(t)
	defer db.Close()
	s := &Store{DB: db, Countries: []string{"PL", "DE", "FR"}}
	if s.OfflineMode(ctx) || s.HomeCountry(ctx) != "" {
		t.Fatal("defaults: offline off, home country automatic")
	}
	s.Put(ctx, "offline", []byte(`{"enabled":true}`))
	if _, err := s.Put(ctx, "region", []byte(`{"currency":"eur","home_country":"de"}`)); err != nil {
		t.Fatal(err)
	}
	if !s.OfflineMode(ctx) || s.HomeCountry(ctx) != "DE" {
		t.Fatal("not saved")
	}
	if _, err := s.Put(ctx, "region", []byte(`{"currency":"euro"}`)); !errors.Is(err, platform.ErrInvalid) {
		t.Errorf("currency: %v", err)
	}
	if _, err := s.Put(ctx, "region", []byte(`{"currency":"","home_country":"XX"}`)); !errors.Is(err, platform.ErrInvalid) {
		t.Errorf("unknown country: %v", err)
	}
	if _, err := s.Put(ctx, "region", []byte(`{"currency":"","home_country":""}`)); err != nil {
		t.Errorf("automatic and no currency: %v", err)
	}
}

func TestRegionFromVersion1(t *testing.T) {
	ctx := context.Background()
	db, _ := storagetest.Open(t)
	defer db.Close()
	s := &Store{DB: db, Countries: []string{"PL"}}
	db.W.ExecContext(ctx, `INSERT INTO platform_settings VALUES ('region', '{"currency":"PLN","polish_first":true}')`)
	if s.HomeCountry(ctx) != "PL" {
		t.Fatal("polish_first not carried over")
	}
}

// EXP-070: the daily copy time for Hyper Backup
func TestBackupCopyTime(t *testing.T) {
	ctx := context.Background()
	db, _ := storagetest.Open(t)
	s := &Store{DB: db}
	if h, m := s.BackupCopyTime(ctx); h != 2 || m != 30 {
		t.Fatalf("default %d:%d", h, m)
	}
	if _, err := s.Put(ctx, "backup", []byte(`{"copy_time":"25:00"}`)); err == nil {
		t.Fatal("bad time accepted")
	}
	if _, err := s.Put(ctx, "backup", []byte(`{"copy_time":"09:30"}`)); err != nil {
		t.Fatal(err)
	}
	if h, m := s.BackupCopyTime(ctx); h != 9 || m != 30 {
		t.Fatalf("got %d:%d", h, m)
	}
}
