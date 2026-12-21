// Package exchange takes the library out in open formats and back in: the
// documented JSON export (library.json, history.ndjson, schema.json), the
// spreadsheet and other apps' formats, the import of an export into an empty
// library, and "Clear all data" (EXP-010..050, EXP-120..140).
//
// Exports are made on the NAS and downloaded only from the owner's web UI;
// there is no export through the phone app or for scripts. The package owns no table: every module reads, loads and
// clears its own (ADR 0005).
package exchange

import (
	"archive/zip"
	"bufio"
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/backup"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/covers"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/importer"
	"github.com/jkijewski/synlibris/backend/internal/jobs"
	"github.com/jkijewski/synlibris/backend/internal/lending"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/media"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/recheck"
	"github.com/jkijewski/synlibris/backend/internal/share"
	"github.com/jkijewski/synlibris/backend/internal/storage"
	"github.com/jkijewski/synlibris/backend/internal/wish"
)

// SchemaVersion is the version of the JSON format this code writes. Within
// a version fields are only added; a removal or rename raises it, and the
// import still reads every older version (EXP-020).
const SchemaVersion = 1

// Format is the value of "format" in every file of an export.
const Format = "synlibris"

//go:embed schema.json
var Schema []byte

//go:embed README.txt
var readme string

// Service makes and reads exports.
type Service struct {
	DB         *storage.DB
	Clock      platform.Clock
	AppVersion string
	Identity   *identity.Service
	Catalog    *catalog.Service
	Lending    *lending.Service
	Wish       *wish.Service
	Lookup     *lookup.Service
	Importer   *importer.Service
	Recheck    *recheck.Service
	Covers     *covers.Service
	Shares     *share.Service
	Jobs       *jobs.Queue
	Backups    *backup.Service
	Media      *media.Store
}

// Library is library.json.
type Library struct {
	Format         string        `json:"format"`
	SchemaVersion  int           `json:"schema_version"`
	ExportedAt     string        `json:"exported_at"`
	AppVersion     string        `json:"app_version"`
	DatabaseSchema int           `json:"database_schema"`
	Contents       Contents      `json:"contents"`
	Family         []storage.Row `json:"family"`
	People         []storage.Row `json:"people"`
	Locations      []storage.Row `json:"locations"`
	Series         []storage.Row `json:"series,omitempty"`
	Items          []storage.Row `json:"items"`
	Friends        []storage.Row `json:"friends"`
	Loans          []storage.Row `json:"loans"`
	Wishlist       []storage.Row `json:"wishlist"`
	APIKeys        []storage.Row `json:"api_keys,omitempty"`
}

// Contents counts what an export holds (shown before an import).
type Contents struct {
	Items    int  `json:"items"`
	Copies   int  `json:"copies"`
	Friends  int  `json:"friends"`
	Loans    int  `json:"loans"`
	Wishes   int  `json:"wishes"`
	Changes  int  `json:"changes"`
	APIKeys  bool `json:"api_keys"`
	Deleted  int  `json:"deleted_items"`
	Accounts int  `json:"accounts"`
}

// Options of the full export.
type Options struct {
	// APIKeys puts the owner's API keys in plain text into library.json
	// (EXP-140). Off by default; the web UI warns strongly.
	APIKeys bool
}

func owner(a identity.Actor) error {
	if !a.IsOwner() {
		return platform.Forbidden("Only the owner can export, import or clear the library.")
	}
	return nil
}

// snapshot reads everything in one read transaction; fn also runs inside it
// (the history is read in the same moment).
func (s *Service) snapshot(ctx context.Context, opt Options, fn func(*Library, *sql.Tx) error) error {
	tx, err := s.DB.R.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	l := &Library{Format: Format, SchemaVersion: SchemaVersion, ExportedAt: storage.Now(s.Clock.Now()), AppVersion: s.AppVersion, DatabaseSchema: storage.Known()}
	if l.Family, err = s.Identity.FamilyTx(ctx, tx); err != nil {
		return err
	}
	cat, err := s.Catalog.DumpTx(ctx, tx)
	if err != nil {
		return err
	}
	l.People, l.Locations, l.Series, l.Items = cat.People, cat.Locations, cat.Series, cat.Items
	lend, err := s.Lending.DumpTx(ctx, tx)
	if err != nil {
		return err
	}
	l.Friends, l.Loans = lend.Friends, lend.Loans
	if l.Wishlist, err = s.Wish.DumpTx(ctx, tx); err != nil {
		return err
	}
	if opt.APIKeys {
		if l.APIKeys, err = s.Lookup.Keys(ctx); err != nil {
			return err
		}
	}
	l.count()
	if l.Contents.Changes, err = audit.CountTx(ctx, tx); err != nil {
		return err
	}
	return fn(l, tx)
}

func (l *Library) count() {
	c := &l.Contents
	c.Items, c.Friends, c.Loans, c.Wishes, c.Accounts, c.APIKeys = 0, len(l.Friends), len(l.Loans), len(l.Wishlist), len(l.Family), len(l.APIKeys) > 0
	for _, it := range l.Items {
		if storage.Str(it, "deleted_at") != "" {
			c.Deleted++
			continue
		}
		c.Items++
		c.Copies += len(list(it, "copies"))
	}
}

// row is l as a Row, so its fields are written in fieldOrder.
func (l *Library) row() storage.Row {
	r := storage.Row{"format": l.Format, "schema_version": l.SchemaVersion, "exported_at": l.ExportedAt, "app_version": l.AppVersion,
		"database_schema": l.DatabaseSchema, "contents": l.Contents, "family": l.Family, "people": l.People, "locations": l.Locations,
		"items": l.Items, "friends": l.Friends, "loans": l.Loans, "wishlist": l.Wishlist}
	if len(l.Series) > 0 {
		r["series"] = l.Series
	}
	if len(l.APIKeys) > 0 {
		r["api_keys"] = l.APIKeys
	}
	return r
}

// list reads a nested list of a row, whether it came from the database
// ([]storage.Row) or from a decoded file ([]any).
func list(r storage.Row, k string) []storage.Row {
	switch v := r[k].(type) {
	case []storage.Row:
		return v
	case []any:
		out := make([]storage.Row, 0, len(v))
		for _, x := range v {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// FileName is the download name of a full export.
func (s *Service) FileName() string {
	return "synlibris-export-" + s.Clock.Now().Format("2006-01-02") + ".zip"
}

// WriteZip writes the full export: library.json, history.ndjson,
// schema.json and README.txt (EXP-010, EXP-020).
func (s *Service) WriteZip(ctx context.Context, a identity.Actor, w io.Writer, opt Options) error {
	if err := owner(a); err != nil {
		return err
	}
	return s.snapshot(ctx, opt, func(l *Library, tx *sql.Tx) error {
		zw := zip.NewWriter(w)
		now := s.Clock.Now()
		create := func(name string) (io.Writer, error) {
			return zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		}
		f, err := create("library.json")
		if err != nil {
			return err
		}
		lj, err := encodeOrdered(l.row(), true)
		if err != nil {
			return err
		}
		if _, err := f.Write(lj); err != nil {
			return err
		}
		h, err := create("history.ndjson")
		if err != nil {
			return err
		}
		bw := bufio.NewWriter(h)
		line := func(r storage.Row) error {
			b, err := encodeOrdered(r, false)
			if err == nil {
				_, err = bw.Write(b)
			}
			return err
		}
		if err := line(storage.Row{"format": Format, "schema_version": SchemaVersion, "exported_at": l.ExportedAt, "file": "history", "changes": l.Contents.Changes}); err != nil {
			return err
		}
		if err := audit.Each(ctx, tx, line); err != nil {
			return err
		}
		if err := bw.Flush(); err != nil {
			return err
		}
		sc, err := create("schema.json")
		if err != nil {
			return err
		}
		if _, err := sc.Write(Schema); err != nil {
			return err
		}
		rd, err := create("README.txt")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(rd, fmt.Sprintf(readme, l.ExportedAt, l.AppVersion, SchemaVersion)); err != nil {
			return err
		}
		return zw.Close()
	})
}

// coverExists tells whether a cover named in an export is a file here.
func (s *Service) coverExists(rel string) bool {
	if s.Media == nil || rel == "" {
		return false
	}
	p, err := s.Media.Path(rel, false)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

func dateOf(ts string) string {
	if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
		return t.Format("2006-01-02")
	}
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}
