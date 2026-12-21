// Package backup makes checked database copies in the shared folder's
// backups/ folder and restores them (EXP-070, EXP-090, NFR-090).
//
// Backups are DSM's job: Hyper Backup copies the synlibris shared folder and
// keeps the versions. The live database (synlibris.db with its -wal and -shm
// files) can change while Hyper Backup reads it, so SynLibris refreshes one
// consistent copy, backups/synlibris-hyperbackup.db, every day at a time the
// owner sets shortly before the Hyper Backup task. Each copy is a SQLite
// VACUUM INTO that is opened and checked (PRAGMA integrity_check) before it
// replaces the previous one, with a manifest (<name>.json) recording the app
// and schema version, the item count and a SHA-256. SynLibris never deletes
// a copy: pre-upgrade, manual and before-restore copies stay until the owner
// removes them.
package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Reasons a snapshot is made; the reason is part of the file name.
const (
	Daily         = "daily"   // the copy for Hyper Backup, always DailyName
	Nightly       = "nightly" // 0.1.0-27 only; old files are listed, never made
	PreUpgrade    = "preupgrade"
	Manual        = "manual"
	BeforeRestore = "before-restore"
	BeforeClear   = "before-clear" // made by "Clear all data" (EXP-130)
)

// DailyName is the one copy for Hyper Backup, replaced every day.
const DailyName = "synlibris-hyperbackup.db"

// Info describes one snapshot.
type Info struct {
	Name          string    `json:"name"`
	Reason        string    `json:"reason"`
	CreatedAt     time.Time `json:"created_at"`
	Size          int64     `json:"size"`
	Items         int       `json:"items"`
	SchemaVersion int       `json:"schema_version"`
	AppVersion    string    `json:"app_version,omitempty"`
	// Integrity is "ok", "failed: …", or "" for a snapshot made before
	// 0.1.0-27 that was never checked.
	Integrity string `json:"integrity"`
	SHA256    string `json:"sha256,omitempty"`
}

// Good reports whether the snapshot passed its check.
func (i Info) Good() bool { return i.Integrity == "ok" }

// manifest is the <name>.json written next to each snapshot.
type manifest struct {
	Format string `json:"format"` // "synlibris-backup"
	Info
}

// Service makes, lists and restores snapshots. It never deletes one.
type Service struct {
	DB         *storage.DB
	DataDir    string // shared folder; the live database is DataDir/synlibris.db
	AppVersion string
	Now        func() time.Time
	Log        *slog.Logger
	// At returns the daily copy time, local hour and minute (Settings →
	// Backups); nil means 02:30.
	At func() (int, int)

	mu          sync.Mutex
	lastAttempt time.Time
}

// Dir is the backups folder.
func (s *Service) Dir() string { return filepath.Join(s.DataDir, "backups") }

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

const stamp = "20060102-150405"

// Make writes and checks a snapshot; Daily replaces the copy for Hyper Backup.
func (s *Service) Make(ctx context.Context, reason string) (Info, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.make(ctx, reason)
}

func (s *Service) make(ctx context.Context, reason string) (Info, error) {
	if err := os.MkdirAll(s.Dir(), 0o750); err != nil {
		return Info{}, err
	}
	now := s.now()
	s.lastAttempt = now
	name := fmt.Sprintf("synlibris-%s-%s.db", now.UTC().Format(stamp), reason)
	if reason == Daily {
		name = DailyName
	}
	final := filepath.Join(s.Dir(), name)
	tmp := filepath.Join(s.Dir(), "."+name+".tmp")
	_ = os.Remove(tmp)
	if err := s.DB.Backup(ctx, tmp); err != nil {
		_ = os.Remove(tmp)
		return Info{}, fmt.Errorf("snapshot: %w", err)
	}
	info, err := Verify(ctx, tmp)
	info.Name, info.Reason, info.CreatedAt, info.AppVersion = name, reason, now.UTC(), s.AppVersion
	if err != nil {
		// keep the bad copy for a look, under a name no tool takes for good
		bad := final + ".bad"
		_ = os.Rename(tmp, bad)
		info.Name = name + ".bad"
		_ = writeManifest(bad, info)
		s.logWarn("backup failed its check", "file", info.Name, "err", err.Error())
		s.cleanTmp()
		return info, err
	}
	if err := os.Rename(tmp, final); err != nil {
		return info, err
	}
	if err := writeManifest(final, info); err != nil {
		return info, err
	}
	s.cleanTmp()
	return info, nil
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.Log != nil {
		s.Log.Warn(msg, args...)
	}
}

// Verify opens a database file read-only and checks it: integrity, schema
// version (not newer than this binary knows) and the number of items.
func Verify(ctx context.Context, path string) (Info, error) {
	info := Info{}
	fi, err := os.Stat(path)
	if err != nil {
		return info, err
	}
	info.Size = fi.Size()
	sum, err := fileSHA256(path)
	if err != nil {
		return info, err
	}
	info.SHA256 = sum
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(ON)")
	if err != nil {
		return info, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		info.Integrity = "failed: " + err.Error()
		return info, errors.New(info.Integrity)
	}
	var msgs []string
	for rows.Next() {
		var m string
		if rows.Scan(&m) == nil {
			msgs = append(msgs, m)
		}
	}
	rows.Close()
	if len(msgs) != 1 || msgs[0] != "ok" {
		if len(msgs) > 3 {
			msgs = msgs[:3]
		}
		info.Integrity = "failed: " + strings.Join(msgs, "; ")
		return info, errors.New(info.Integrity)
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&info.SchemaVersion); err != nil {
		info.Integrity = "failed: not a SynLibris database"
		return info, errors.New(info.Integrity)
	}
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_item WHERE deleted_at IS NULL`).Scan(&info.Items)
	info.Integrity = "ok"
	return info, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeManifest(dbPath string, info Info) error {
	b, err := json.MarshalIndent(manifest{Format: "synlibris-backup", Info: info}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(strings.TrimSuffix(strings.TrimSuffix(dbPath, ".bad"), ".db")+manifestSuffix(dbPath), append(b, '\n'), 0o640)
}

func manifestSuffix(dbPath string) string {
	if strings.HasSuffix(dbPath, ".bad") {
		return ".db.bad.json"
	}
	return ".json"
}

// List returns the snapshots, newest first. Bad ones are listed too.
func (s *Service) List() ([]Info, error) {
	es, err := os.ReadDir(s.Dir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Info
	for _, e := range es {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || !(strings.HasSuffix(n, ".db") || strings.HasSuffix(n, ".db.bad")) {
			continue
		}
		info := Info{Name: n}
		base := strings.TrimSuffix(strings.TrimSuffix(n, ".bad"), ".db")
		mf := base + ".json"
		if strings.HasSuffix(n, ".bad") {
			mf = base + ".db.bad.json"
		}
		if b, err := os.ReadFile(filepath.Join(s.Dir(), mf)); err == nil {
			var m manifest
			if json.Unmarshal(b, &m) == nil {
				info = m.Info
				info.Name = n
			}
		}
		if info.Reason == "" || info.CreatedAt.IsZero() {
			// file from before 0.1.0-27: synlibris-YYYYMMDD-HHMMSS-<reason>.db
			parts := strings.SplitN(strings.TrimPrefix(base, "synlibris-"), "-", 3)
			if len(parts) == 3 {
				if t, err := time.Parse(stamp, parts[0]+"-"+parts[1]); err == nil {
					info.CreatedAt, info.Reason = t.UTC(), parts[2]
				}
			}
		}
		if info.Reason == "" && strings.HasPrefix(n, DailyName) {
			info.Reason = Daily
		}
		if info.CreatedAt.IsZero() {
			if fi, err := e.Info(); err == nil {
				info.CreatedAt = fi.ModTime().UTC()
			}
		}
		if fi, err := e.Info(); err == nil {
			info.Size = fi.Size()
		}
		if strings.HasSuffix(n, ".bad") && !strings.HasPrefix(info.Integrity, "failed") {
			info.Integrity = "failed"
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

// Status is the backup state shown in health and the web UI.
type Status struct {
	LastGood   *Info  `json:"last_good,omitempty"`
	LastFailed *Info  `json:"last_failed,omitempty"`
	Warning    string `json:"warning,omitempty"`
	NextCopy   string `json:"next_copy"` // next refresh of the copy for Hyper Backup
	CopyTime   string `json:"copy_time"` // HH:MM, NAS local time
}

// MaxAge is how old the newest good snapshot may be before health warns.
const MaxAge = 49 * time.Hour

// State reports the newest good and failed snapshots and a warning when
// the copy for Hyper Backup failed its check or is more than 2 days old.
func (s *Service) State() Status {
	list, _ := s.List()
	var st Status
	var daily, dailyBad *Info
	for i := range list {
		b := list[i]
		if b.Good() && st.LastGood == nil {
			st.LastGood = &b
		}
		if strings.HasPrefix(b.Integrity, "failed") && st.LastFailed == nil {
			st.LastFailed = &b
		}
		if b.Reason == Daily && b.Good() && daily == nil {
			daily = &b
		}
		if b.Reason == Daily && strings.HasPrefix(b.Integrity, "failed") && dailyBad == nil {
			dailyBad = &b
		}
	}
	now := s.now()
	switch {
	case dailyBad != nil && (daily == nil || dailyBad.CreatedAt.After(daily.CreatedAt)):
		st.Warning = "The last copy for Hyper Backup failed its check (backups/" + dailyBad.Name + "). Check the disk in Storage Manager."
	case daily == nil:
		st.Warning = "The copy for Hyper Backup (backups/" + DailyName + ") has not been made yet."
	case now.Sub(daily.CreatedAt) > MaxAge:
		st.Warning = "The copy for Hyper Backup (backups/" + DailyName + ") is more than 2 days old."
	}
	h, m := s.at()
	st.CopyTime = fmt.Sprintf("%02d:%02d", h, m)
	l := now.Local()
	next := time.Date(l.Year(), l.Month(), l.Day(), h, m, 0, 0, time.Local)
	if !next.After(l) {
		next = next.AddDate(0, 0, 1)
	}
	st.NextCopy = next.UTC().Format(time.RFC3339)
	return st
}

func (s *Service) at() (int, int) {
	if s.At != nil {
		return s.At()
	}
	return 2, 30
}

// RunIfDue refreshes the copy for Hyper Backup once a day after the set
// time, or as soon as the NAS is up again if it was off then. A failed
// attempt is retried after an hour.
func (s *Service) RunIfDue(ctx context.Context) (bool, error) {
	h, m := s.at()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Local()
	due := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, time.Local)
	if now.Before(due) || now.Sub(s.lastAttempt) < time.Hour {
		return false, nil
	}
	list, _ := s.List()
	for _, b := range list {
		if b.Reason == Daily && b.Good() && !b.CreatedAt.Before(due) {
			return false, nil
		}
	}
	_, err := s.make(ctx, Daily)
	return true, err
}

// cleanTmp removes leftovers of an interrupted copy (never a finished one).
func (s *Service) cleanTmp() {
	if es, err := os.ReadDir(s.Dir()); err == nil {
		for _, e := range es {
			if strings.HasPrefix(e.Name(), ".") && strings.HasSuffix(e.Name(), ".tmp") {
				if fi, err := e.Info(); err == nil && s.now().Sub(fi.ModTime()) > time.Hour {
					_ = os.Remove(filepath.Join(s.Dir(), e.Name()))
				}
			}
		}
	}
}
