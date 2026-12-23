// Package app wires the modules together: one database, one job queue, and
// the services the HTTP adapter calls.
package app

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/backup"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/covers"
	"github.com/jkijewski/synlibris/backend/internal/diag"
	"github.com/jkijewski/synlibris/backend/internal/exchange"
	"github.com/jkijewski/synlibris/backend/internal/idempotency"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/importer"
	"github.com/jkijewski/synlibris/backend/internal/jobs"
	"github.com/jkijewski/synlibris/backend/internal/lending"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/media"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/recheck"
	"github.com/jkijewski/synlibris/backend/internal/recognition"
	"github.com/jkijewski/synlibris/backend/internal/reports"
	"github.com/jkijewski/synlibris/backend/internal/secrets"
	"github.com/jkijewski/synlibris/backend/internal/settings"
	"github.com/jkijewski/synlibris/backend/internal/share"
	"github.com/jkijewski/synlibris/backend/internal/storage"
	"github.com/jkijewski/synlibris/backend/internal/wish"
)

// Version is the package version, set at build time with -ldflags.
var Version = "0.1.0-dev"

// TestBuild is "yes" in test builds (SYNLIBRIS_TEST_BUILD=yes spk/build.sh, or
// -ldflags "-X …/internal/app.TestBuild=yes"). Only they offer debug mode
// (NFR-200); release builds remove photos an earlier test build kept.
var TestBuild = ""

// API versions (NFR-130): changed only when the interface changes.
const (
	APIVersion       = "1.14"
	OldestAPIVersion = "1.0"
)

// Config locates the data.
type Config struct {
	DataDir   string // shared folder: database, covers, backups
	VarDir    string // package var folder: key file, pid
	UserAgent string
}

// App holds the services.
type App struct {
	Cfg        Config
	DB         *storage.DB
	Clock      platform.Clock
	Log        *slog.Logger
	Identity   *identity.Service
	Catalog    *catalog.Service
	Lookup     *lookup.Service
	Fetcher    *lookup.HTTPFetcher
	Guard      *lookup.Guard
	Settings   *settings.Store
	Media      *media.Store
	Recognizer *recognition.Recognizer
	Covers     *covers.Service
	Recheck    *recheck.Service
	Import     *importer.Service
	Jobs       *jobs.Queue
	Diag       *diag.Recorder     // debug mode photos (NFR-200)
	Shares     *share.Service     // shared lists (SHARE-*)
	Lending    *lending.Service   // friends and loans (LEND-*)
	Wish       *wish.Service      // each person's own wishlist (WISH-*)
	Backups    *backup.Service    // checked snapshots in backups/ (EXP-070)
	Exchange   *exchange.Service  // exports, import of an export, clear all data (EXP-010..150)
	Reports    *reports.Service   // the Reports page (SRCH-060..090)
	Box        *secrets.Box       // API-key encryption (LKP-090, EXP-110)
	Idem       *idempotency.Store // answers to retried create requests (NFR-130)
	Started    time.Time
}

// DBPath is where the database lives.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "synlibris.db") }

// BackupDir holds the copy for Hyper Backup and the preupgrade, manual and
// before-restore copies.
func (c Config) BackupDir() string { return filepath.Join(c.DataDir, "backups") }

// DebugDir holds debug mode photos (NFR-200), in the admins-only shared folder.
func (c Config) DebugDir() string { return filepath.Join(c.DataDir, "debug-photos") }

// New opens the database and builds the services.
func New(ctx context.Context, cfg Config, log *slog.Logger) (*App, error) {
	for _, d := range []string{cfg.DataDir, cfg.VarDir, cfg.BackupDir()} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
	}
	db, err := storage.Open(ctx, cfg.DBPath())
	if err != nil {
		return nil, err
	}
	box, err := secrets.Load(filepath.Join(cfg.VarDir, "secrets.key"))
	if err != nil {
		db.Close()
		return nil, err
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "SynLibris/" + Version + " (home library; +https://github.com/jkijewski/synlibris)"
	}
	clock := platform.SystemClock{}
	a := &App{Cfg: cfg, DB: db, Clock: clock, Log: log, Started: time.Now(), Box: box}
	a.Backups = &backup.Service{DB: db, DataDir: cfg.DataDir, AppVersion: Version, Log: log}
	routing := lookup.DefaultRouting()
	a.Settings = &settings.Store{DB: db, DebugAllowed: TestBuild == "yes"}
	a.Backups.At = func() (int, int) { return a.Settings.BackupCopyTime(context.Background()) }
	for _, c := range routing.Countries {
		a.Settings.Countries = append(a.Settings.Countries, c.Code)
	}
	a.Identity = &identity.Service{DB: db, Clock: clock}
	a.Idem = &idempotency.Store{DB: db, Clock: clock}
	a.Identity.OnOwnerPassword = a.keepKeyWithPassword
	a.Jobs = jobs.New(db, clock, log)
	a.Catalog = &catalog.Service{DB: db, Clock: clock, Jobs: a.Jobs}
	a.Guard = &lookup.Guard{Log: log}
	client := a.Guard.Client(cfg.UserAgent)
	a.Fetcher = &lookup.HTTPFetcher{DB: db, Client: client, Clock: clock, Intervals: map[string]time.Duration{covers.OLCovers: 4 * time.Second,
		"theaudiodb": 2500 * time.Millisecond}, // free key: 30 requests a minute
		TTL: func(source string) time.Duration {
			for _, p := range lookup.All() {
				if p.Info().Name == source {
					return p.Info().CacheTTL
				}
			}
			return 0
		}}
	a.Lookup = &lookup.Service{DB: db, Fetcher: a.Fetcher, Providers: lookup.All(), Routing: routing, Box: box, Clock: clock,
		Guard: a.Guard, UsedToday: a.Fetcher.UsedToday, HomeCountry: a.Settings.HomeCountry, Offline: a.Settings.OfflineMode}
	a.Fetcher.Budget = func(s string) int { return a.Lookup.Budget(context.Background(), s) }
	a.Lookup.RefreshGuard(ctx)
	a.Media = &media.Store{Root: cfg.DataDir}
	a.Diag = &diag.Recorder{Dir: cfg.DebugDir()}
	if !a.Settings.DebugAllowed {
		// NFR-200: no debug photos stay on the NAS after moving to a release build
		if _, err := os.Stat(cfg.DebugDir()); err == nil {
			platform.BestEffort("remove debug photos of a test build", os.RemoveAll(cfg.DebugDir()))
			log.Info("removed the debug photos kept by a test build", "dir", cfg.DebugDir())
		}
	}
	a.Recognizer = &recognition.Recognizer{}
	if t := newOCR(ModelsDir(), log); t != nil {
		a.Recognizer.OCR = t
	}
	a.Jobs.Register("fetch_cover", jobs.Prompt, a.fetchCover)
	a.Covers = &covers.Service{DB: db, Clock: clock, Catalog: a.Catalog, Lookup: a.Lookup, Fetch: a.Fetcher, Media: a.Media, Jobs: a.Jobs, Log: log}
	a.Jobs.Register(covers.JobKind, jobs.Background, a.Covers.Step)
	a.Import = &importer.Service{DB: db, Clock: clock, Catalog: a.Catalog, Lookup: a.Lookup, Jobs: a.Jobs}
	a.Jobs.Register("import_enrich", jobs.Background, a.Import.Enrich)
	a.Recheck = &recheck.Service{DB: db, Clock: clock, Catalog: a.Catalog, Lookup: a.Lookup, Jobs: a.Jobs, Log: log}
	a.Jobs.Register(recheck.JobKind, jobs.Background, a.Recheck.Step)
	a.Shares = &share.Service{DB: db, Clock: clock, Settings: a.Settings, Catalog: a.Catalog}
	a.Identity.OnUserRemoved = a.Shares.UserRemoved
	a.Lending = &lending.Service{DB: db, Clock: clock, Catalog: a.Catalog, Settings: a.Settings}
	a.Import.Loans = a.Lending
	a.Catalog.CopyLeft = a.Lending.CopyLeft
	a.Wish = &wish.Service{DB: db, Clock: clock, Catalog: a.Catalog, Settings: a.Settings, Jobs: a.Jobs}
	a.Catalog.CopyAdded = a.Wish.CopyAdded
	a.Jobs.Register(wish.CoverJob, jobs.Prompt, a.fetchWishCover)
	a.Shares.Wishes = func(ctx context.Context, userID string) ([]share.Wished, error) {
		ws, err := a.Wish.Shareables(ctx, userID)
		out := make([]share.Wished, len(ws))
		for i, w := range ws {
			out[i] = share.Wished(w)
		}
		return out, err
	}
	a.Reports = &reports.Service{Catalog: a.Catalog, Lending: a.Lending, Clock: clock, Currency: a.Settings.Currency}
	a.Exchange = &exchange.Service{DB: db, Clock: clock, AppVersion: Version, Identity: a.Identity, Catalog: a.Catalog, Lending: a.Lending,
		Wish: a.Wish, Lookup: a.Lookup, Importer: a.Import, Recheck: a.Recheck, Covers: a.Covers, Shares: a.Shares, Jobs: a.Jobs,
		Backups: a.Backups, Media: a.Media}
	return a, nil
}

// RefreshEvery is how often cached covers are checked for expiry (LKP-130).
const RefreshEvery = 10 * time.Minute

// Maintain runs periodic housekeeping until ctx ends: the daily copy for
// Hyper Backup (EXP-070), and cached covers whose time is up are refreshed or deleted
// (LKP-130).
func (a *App) Maintain(ctx context.Context) {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := platform.Safely(func() error { a.maintainOnce(ctx); return nil }); err != nil {
			a.Log.Error("housekeeping failed", "err", err.Error())
		}
		t.Reset(RefreshEvery)
	}
}

func (a *App) maintainOnce(ctx context.Context) {
	if ran, err := a.Backups.RunIfDue(ctx); err != nil {
		a.Log.Error("copy for Hyper Backup failed", "err", err.Error())
	} else if ran {
		a.Log.Info("copy for Hyper Backup refreshed", "file", "backups/synlibris-hyperbackup.db")
	}
	if n, d, err := a.Covers.RefreshCached(ctx); err != nil {
		a.Log.Warn("cached covers not refreshed", "err", err.Error())
	} else if n+d > 0 {
		a.Log.Info("cached covers", "renewed", n, "deleted", d)
	}
}

// Close stops using the database.
func (a *App) Close() error { return a.DB.Close() }

// fetchCover downloads the first cover that works, in priority order (LKP-130).
func (a *App) fetchCover(ctx context.Context, payload json.RawMessage) error {
	var p struct {
		ItemID string   `json:"item_id"`
		URLs   []string `json:"urls"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil // bad payload: drop
	}
	if p, _ := a.Catalog.CoverPath(ctx, identity.Actor{Role: identity.RoleOwner}, p.ItemID); p != "" {
		return nil // already has a cover (own photo wins)
	}
	for _, u := range p.URLs {
		src := a.sourceOfURL(u)
		if src == "dnb" {
			continue // DNB/MVB covers are licensed to libraries only (design 09)
		}
		// Take keeps Google Books and Discogs images only as a cache (LKP-130)
		ok, why, err := a.Covers.Take(ctx, p.ItemID, src, u, "")
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		a.Log.Info("cover not used", "source", src, "reason", why)
	}
	return nil // no cover available is not worth retrying; the item stays in the "no cover" report
}

// fetchWishCover downloads the first usable cover of a new wishlist entry.
// Covers a source lets us keep only as a cache (Google Books, Discogs) and
// DNB covers are not used for wishes (LKP-130, design 09).
func (a *App) fetchWishCover(ctx context.Context, payload json.RawMessage) error {
	var p struct {
		EntryID string   `json:"entry_id"`
		URLs    []string `json:"urls"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil
	}
	if has, err := a.Wish.HasCover(ctx, p.EntryID); err != nil || has {
		return err
	}
	for _, u := range p.URLs {
		src := a.sourceOfURL(u)
		if _, cached := covers.CacheOnly[src]; cached || src == "dnb" {
			continue
		}
		b, why := a.Covers.Download(ctx, src, u)
		if why != "" {
			a.Log.Info("wish cover not used", "source", src, "reason", why)
			continue
		}
		rel, err := a.Media.Save(b)
		if err != nil {
			continue
		}
		if err := a.Wish.SetCover(ctx, p.EntryID, rel, src, u); err != nil {
			_ = a.Media.Remove(rel)
			return err
		}
		return nil
	}
	return nil
}

// sourceOfURL names the source serving a cover URL, from the sources' hosts.
func (a *App) sourceOfURL(u string) string {
	if src := lookup.SourceOfURL(a.Lookup.Providers, u); src != "" {
		return src
	}
	if strings.Contains(u, "dnb.de") {
		return "dnb" // portal.dnb.de cover service: never used (design 09)
	}
	return "web"
}

// Health is GET /api/v1/health (NFR-140).
type Health struct {
	Status     string            `json:"status"` // ok, warning, error
	Version    string            `json:"version"`
	APIVersion string            `json:"api_version"`
	Database   string            `json:"database,omitempty"`
	DiskFreeMB int64             `json:"disk_free_mb,omitempty"`
	LastBackup string            `json:"last_backup,omitempty"` // time of the newest checked backup
	Backup     *backup.Status    `json:"backup,omitempty"`
	JobsQueued int               `json:"jobs_queued"`
	JobsFailed int               `json:"jobs_failed"`
	Sources    map[string]string `json:"sources,omitempty"`
	Warnings   []string          `json:"warnings,omitempty"`
	UptimeSec  int64             `json:"uptime_seconds"`
}

// Health checks the database, disk, backups, job queue and sources.
func (a *App) Health(ctx context.Context) Health {
	h := Health{Status: "ok", Version: Version, APIVersion: APIVersion, Database: "ok", UptimeSec: int64(time.Since(a.Started).Seconds())}
	var one int
	if err := a.DB.R.QueryRowContext(ctx, `SELECT 1`).Scan(&one); err != nil {
		h.Status, h.Database = "error", "error"
		h.Warnings = append(h.Warnings, "database not readable")
	}
	var st syscall.Statfs_t
	if syscall.Statfs(a.Cfg.DataDir, &st) == nil {
		h.DiskFreeMB = int64(st.Bavail) * int64(st.Bsize) / (1 << 20)
		if h.DiskFreeMB < 500 {
			h.Warnings = append(h.Warnings, "less than 500 MB free in the SynLibris shared folder")
		}
	}
	bs := a.Backups.State()
	h.Backup = &bs
	if bs.LastGood != nil {
		h.LastBackup = bs.LastGood.CreatedAt.Format(time.RFC3339)
	}
	if bs.Warning != "" {
		h.Warnings = append(h.Warnings, bs.Warning)
	}
	h.JobsQueued, h.JobsFailed = a.Jobs.Pending(ctx)
	h.Sources = map[string]string{}
	for _, s := range a.Lookup.Sources(ctx, true) {
		switch {
		case s.KeyUnreadable:
			h.Sources[s.Name] = "warning"
			h.Warnings = append(h.Warnings, s.Label+": the saved key cannot be read. Sign in to the web UI again, or enter the key again in Settings > Sources.")
		case !s.Active:
			h.Sources[s.Name] = "off"
		case s.PausedUntil != "" && s.PausedUntil > storage.Now(time.Now()):
			h.Sources[s.Name] = "paused"
		case strings.HasPrefix(s.LastTestResult, "Connected") || s.LastTestResult == "":
			h.Sources[s.Name] = "ok"
		default:
			h.Sources[s.Name] = "warning"
			h.Warnings = append(h.Warnings, s.Label+": "+s.LastTestResult)
		}
	}
	if h.Status == "ok" && len(h.Warnings) > 0 {
		h.Status = "warning"
	}
	return h
}

// Backup makes a checked snapshot named by reason (NFR-090 preupgrade,
// EXP-070) and returns its path.
func (a *App) Backup(ctx context.Context, reason string) (string, error) {
	info, err := a.Backups.Make(ctx, reason)
	return filepath.Join(a.Cfg.BackupDir(), info.Name), err
}

// DetectFingerprint connects to the configured app address and returns the
// SHA-256 fingerprint of the certificate it presents (ACC-050). This is a
// connection to the owner's own NAS address, not to a catalogue.
func DetectFingerprint(ctx context.Context, address string, port int) (string, error) {
	host := strings.TrimPrefix(address, "https://")
	if host == "" {
		return "", platform.Invalid("no_address", "Set the app address first.")
	}
	d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{InsecureSkipVerify: true, ServerName: host}} // #nosec G402: we only read the certificate
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, fmt.Sprint(port)))
	if err != nil {
		return "", platform.Invalid("unreachable", "Could not connect to "+host+": "+err.Error())
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return "", platform.Invalid("no_cert", "The address did not present a certificate.")
	}
	return Fingerprint(certs[0].Raw), nil
}

// Fingerprint formats SHA-256 of DER bytes as AB:CD:…
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// ResetOwnerFromFile applies a password reset placed by a DSM administrator in
// the shared folder (ACC-030): the file is read once at start and deleted.
func (a *App) ResetOwnerFromFile(ctx context.Context) (bool, error) {
	p := filepath.Join(a.Cfg.DataDir, "reset-owner-password.txt")
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer os.Remove(p)
	pw := strings.TrimRight(string(b), "\r\n")
	if err := a.Identity.SetOwner(ctx, "", pw); err != nil {
		return false, err
	}
	return true, nil
}
