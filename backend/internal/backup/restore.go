package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// RequestFile, placed in the shared folder by a DSM administrator, asks the
// server to restore a snapshot when it starts (EXP-090). Its first line names
// the snapshot: a file in backups/ or a path inside the shared folder.
const RequestFile = "restore.txt"

// ResultFile reports the outcome of a restore request.
const ResultFile = "restore-result.txt"

// Restore replaces the live database with the snapshot src while SynLibris is
// stopped. The current database is first saved as a before-restore snapshot
// (or, if it cannot be read, moved aside as it is), so a restore can itself
// be undone. Stale -wal/-shm files are removed: they belong to the old
// database and would damage the restored one. Migrations run at next start.
func Restore(ctx context.Context, dataDir, src, appVersion string, now time.Time) (saved string, info Info, err error) {
	dir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", info, err
	}
	src, err = resolve(dataDir, src)
	if err != nil {
		return "", info, err
	}
	info, err = Verify(ctx, src)
	if err != nil {
		return "", info, fmt.Errorf("%s cannot be restored: %w", filepath.Base(src), err)
	}
	if b, err := os.ReadFile(strings.TrimSuffix(src, ".db") + ".json"); err == nil {
		var m manifest
		if json.Unmarshal(b, &m) == nil {
			info.AppVersion = m.AppVersion
		}
	}
	if known := storage.Known(); info.SchemaVersion > known {
		return "", info, fmt.Errorf("%s was made by a newer SynLibris (schema %d, this version knows %d): install the newer package first", filepath.Base(src), info.SchemaVersion, known)
	}
	live := filepath.Join(dataDir, "synlibris.db")
	if _, err := os.Stat(live); err == nil {
		saved, err = saveCurrent(ctx, dataDir, live, appVersion, now)
		if err != nil {
			return "", info, fmt.Errorf("could not save the current database first, nothing was changed: %w", err)
		}
		sameOwnerAs(dataDir, filepath.Join(dir, saved), filepath.Join(dir, strings.TrimSuffix(saved, ".db")+".json"))
	}
	tmp := live + ".restore.tmp"
	if err := copyFile(src, tmp); err != nil {
		_ = os.Remove(tmp)
		return saved, info, err
	}
	for _, suf := range []string{"-wal", "-shm"} {
		if err := os.Remove(live + suf); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(tmp)
			return saved, info, err
		}
	}
	if err := os.Rename(tmp, live); err != nil {
		return saved, info, err
	}
	sameOwnerAs(dataDir, live)
	return saved, info, nil
}

// sameOwnerAs gives files the owner of the shared folder when the restore
// was run by root (e.g. over SSH with sudo), so the package user can still
// write the database.
func sameOwnerAs(dir string, paths ...string) {
	if os.Geteuid() != 0 {
		return
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	for _, p := range paths {
		_ = os.Lchown(p, int(st.Uid), int(st.Gid))
	}
}

// resolve finds src: an absolute path inside the shared folder, a path
// relative to it, or a file name in backups/.
func resolve(dataDir, src string) (string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", errors.New("no backup named")
	}
	cands := []string{filepath.Join(dataDir, "backups", src), filepath.Join(dataDir, src)}
	if filepath.IsAbs(src) {
		cands = []string{src}
	}
	for _, c := range cands {
		c = filepath.Clean(c)
		if fi, err := os.Stat(c); err == nil && fi.Mode().IsRegular() {
			return c, nil
		}
	}
	return "", fmt.Errorf("backup %q not found in %s", src, filepath.Join(dataDir, "backups"))
}

// saveCurrent keeps the live database as a checked before-restore snapshot.
func saveCurrent(ctx context.Context, dataDir, live, appVersion string, now time.Time) (string, error) {
	dir := filepath.Join(dataDir, "backups")
	name := fmt.Sprintf("synlibris-%s-%s.db", now.UTC().Format(stamp), BeforeRestore)
	dst := filepath.Join(dir, name)
	db, err := sql.Open("sqlite", "file:"+live+"?_pragma=busy_timeout(5000)")
	if err == nil {
		db.SetMaxOpenConns(1)
		_, err = db.ExecContext(ctx, `VACUUM INTO ?`, dst)
		db.Close()
	}
	if err == nil {
		info, verr := Verify(ctx, dst)
		info.Name, info.Reason, info.CreatedAt, info.AppVersion = name, BeforeRestore, now.UTC(), appVersion
		if verr == nil {
			return name, writeManifest(dst, info)
		}
		_ = os.Remove(dst)
	}
	// the live database cannot be copied (damaged?): move its files aside as they are
	raw := filepath.Join(dir, fmt.Sprintf("synlibris-%s-%s-raw", now.UTC().Format(stamp), BeforeRestore))
	if err := os.MkdirAll(raw, 0o750); err != nil {
		return "", err
	}
	for _, suf := range []string{"", "-wal", "-shm"} {
		if err := copyFile(live+suf, filepath.Join(raw, "synlibris.db"+suf)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return filepath.Base(raw) + "/", nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// RestoreFromRequest carries out a restore.txt request, if there is one, and
// writes restore-result.txt. It runs at start, before the database is opened.
func RestoreFromRequest(ctx context.Context, dataDir, appVersion string, now time.Time) (bool, error) {
	req := filepath.Join(dataDir, RequestFile)
	b, err := os.ReadFile(req)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_ = os.Remove(req) // one attempt only, whatever happens
	name := strings.TrimSpace(strings.SplitN(strings.TrimPrefix(string(b), "\ufeff"), "\n", 2)[0])
	saved, info, err := Restore(ctx, dataDir, name, appVersion, now)
	var msg string
	if err != nil {
		msg = fmt.Sprintf("%s\nRestore FAILED: %v\nThe database was not changed.\n", now.Format(time.RFC3339), err)
	} else {
		msg = fmt.Sprintf("%s\nRestored %s (%d items, schema %d, made by SynLibris %s).\n", now.Format(time.RFC3339), name, info.Items, info.SchemaVersion, orUnknown(info.AppVersion))
		if saved != "" {
			msg += "The database from before the restore is saved as backups/" + saved + "\nTo undo the restore, name that file in restore.txt and start SynLibris again.\n"
		}
	}
	_ = os.WriteFile(filepath.Join(dataDir, ResultFile), []byte(msg), 0o640)
	return err == nil, err
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown version"
	}
	return s
}
