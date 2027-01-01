package exchange

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lending"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// MaxImportBytes limits an uploaded export (the zip or library.json).
const MaxImportBytes = 200 << 20

// Limits of an export once unpacked (NFR-060), so a crafted file cannot fill
// the NAS's memory. An item takes about 2 KB of library.json, up to 60 values
// and 10 objects (its copies, people, codes), a change about 500 bytes of
// history.
const (
	maxLibraryJSON    = 64 << 20
	maxLibraryValues  = 5_000_000
	maxLibraryObjects = 1_000_000
	maxHistoryJSON    = 100 << 20
	maxHistoryLines   = 1_000_000
)

var errTooLarge = bad("The export is too large for SynLibris to read.")

// Parsed is an export read from an upload.
type Parsed struct {
	lib     *Library
	history [][]byte // history.ndjson lines after its header
}

// Check is the answer before an import: what the file holds and whether
// this library can take it (EXP-120).
type Check struct {
	Contents     Contents `json:"contents"`
	ExportedAt   string   `json:"exported_at"`
	AppVersion   string   `json:"app_version"`
	Empty        bool     `json:"library_empty"`
	Imported     bool     `json:"imported"`
	KeysImported int      `json:"api_keys_imported,omitempty"`
}

func bad(msg string) error { return platform.Invalid("bad_export", msg) }

// Parse reads a SynLibris export: the zip as downloaded, or its
// library.json alone (then without history).
func Parse(b []byte) (*Parsed, error) {
	p := &Parsed{}
	var libJSON, hist []byte
	if bytes.HasPrefix(b, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, bad("The file is not a readable zip.")
		}
		for _, f := range zr.File {
			name := f.Name[strings.LastIndex(f.Name, "/")+1:]
			if name != "library.json" && name != "history.ndjson" {
				continue
			}
			limit := int64(maxLibraryJSON)
			if name == "history.ndjson" {
				limit = maxHistoryJSON
			}
			rc, err := f.Open()
			if err != nil {
				return nil, bad("The zip could not be read: " + err.Error())
			}
			data, err := io.ReadAll(io.LimitReader(rc, limit+1))
			rc.Close()
			if err != nil {
				return nil, bad("The zip could not be read: " + err.Error())
			}
			if int64(len(data)) > limit {
				return nil, errTooLarge
			}
			if name == "library.json" {
				libJSON = data
			} else {
				hist = data
			}
		}
		if libJSON == nil {
			return nil, bad("This zip holds no library.json: it is not a SynLibris export.")
		}
	} else {
		libJSON = b
	}
	// every value needs one of these characters: a cheap upper bound before
	// anything is built in memory
	objects := bytes.Count(libJSON, []byte("{"))
	values := objects + bytes.Count(libJSON, []byte(",")) + bytes.Count(libJSON, []byte("["))
	if len(libJSON) > maxLibraryJSON || objects > maxLibraryObjects || values > maxLibraryValues {
		return nil, errTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(libJSON))
	dec.UseNumber()
	var head struct {
		Format        string      `json:"format"`
		SchemaVersion json.Number `json:"schema_version"`
	}
	if err := json.Unmarshal(libJSON, &head); err != nil || head.Format != Format {
		return nil, bad("This is not a SynLibris export (library.json must start with \"format\": \"synlibris\").")
	}
	if v, err := head.SchemaVersion.Int64(); err != nil || v < 1 {
		return nil, bad("The export has no valid schema_version.")
	} else if v > SchemaVersion {
		return nil, bad(fmt.Sprintf("The export was made by a newer SynLibris (format version %d; this one reads up to %d). Install the newer package first.", v, SchemaVersion))
	}
	p.lib = &Library{}
	if err := dec.Decode(p.lib); err != nil {
		return nil, bad("library.json could not be read: " + err.Error())
	}
	p.lib.count()
	if hist != nil {
		first := true
		for line := range bytes.Lines(hist) {
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			if first {
				first = false
				var h struct {
					Format string `json:"format"`
				}
				if json.Unmarshal(line, &h) == nil && h.Format == Format {
					continue // the header line
				}
			}
			if len(p.history) == maxHistoryLines {
				return nil, errTooLarge
			}
			p.history = append(p.history, line)
		}
	}
	p.lib.Contents.Changes = len(p.history)
	return p, nil
}

// Import checks an export and, unless dryRun, loads it into this library,
// which must be empty (EXP-120). Ids, dates and history are kept; the
// export's owner becomes this NAS's owner; other family members keep their
// accounts or get one without phones. API keys in the export are saved,
// encrypted, after the library is in.
func (s *Service) Import(ctx context.Context, a identity.Actor, b []byte, dryRun bool) (*Check, error) {
	if err := owner(a); err != nil {
		return nil, err
	}
	p, err := Parse(b)
	if err != nil {
		return nil, err
	}
	l := p.lib
	ch := &Check{Contents: l.Contents, ExportedAt: l.ExportedAt, AppVersion: l.AppVersion}
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	empty, err := s.Catalog.IsEmptyTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, count := range []func() (int, error){
		func() (int, error) { return s.Lending.CountTx(ctx, tx) },
		func() (int, error) { return s.Wish.CountTx(ctx, tx) },
		func() (int, error) { return audit.CountTx(ctx, tx) },
	} {
		n, err := count()
		if err != nil {
			return nil, err
		}
		empty = empty && n == 0
	}
	ch.Empty = empty
	if dryRun {
		return ch, nil
	}
	if !empty {
		return nil, &platform.Error{Kind: platform.ErrConflict, Code: "library_not_empty",
			Message: "An export can only be imported into an empty library. Use \"Clear all data\" first (a checked copy is made before anything is deleted)."}
	}
	user, err := s.Identity.AdoptFamilyTx(ctx, tx, l.Family)
	if err != nil {
		return nil, err
	}
	// a cover file the export names but this NAS does not have is dropped:
	// "Fetch missing covers" can find it again
	for _, it := range l.Items {
		if c := storage.Str(it, "cover_path"); c != "" && !s.coverExists(c) {
			for _, k := range []string{"cover_path", "cover_source", "cover_source_url", "cover_image_url", "cover_expires_at",
				"cover_origin_url", "cover_fetched_at", "cover_licence_class", "cover_licence_note"} {
				delete(it, k)
			}
		}
	}
	for _, e := range l.Wishlist {
		if c := storage.Str(e, "cover_path"); c != "" && !s.coverExists(c) {
			for _, k := range []string{"cover_path", "cover_source", "cover_origin_url", "cover_fetched_at", "cover_licence_class", "cover_licence_note"} {
				delete(e, k)
			}
		}
	}
	if err := s.Catalog.LoadTx(ctx, tx, &catalog.Dump{People: l.People, Locations: l.Locations, Series: l.Series, Items: l.Items}, user); err != nil {
		return nil, loadErr("items", err)
	}
	if err := s.Lending.LoadTx(ctx, tx, &lending.Dump{Friends: l.Friends, Loans: l.Loans}, user); err != nil {
		return nil, loadErr("friends and loans", err)
	}
	if err := s.Wish.LoadTx(ctx, tx, l.Wishlist, user); err != nil {
		return nil, loadErr("wishlists", err)
	}
	for i, line := range p.history {
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.UseNumber()
		var r storage.Row
		if err := dec.Decode(&r); err != nil {
			return nil, bad(fmt.Sprintf("history.ndjson line %d could not be read.", i+2))
		}
		if err := audit.LoadTx(ctx, tx, r, user); err != nil {
			return nil, loadErr("history", err)
		}
	}
	if err := s.Lending.ForgetDeletedTx(ctx, tx); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	ch.Imported = true
	for _, k := range l.APIKeys {
		if err := s.Lookup.SetCredential(ctx, storage.Str(k, "source"), storage.Str(k, "key")); err == nil {
			ch.KeysImported++
		}
	}
	if s.Jobs != nil {
		s.Jobs.Wake()
	}
	return ch, nil
}

func loadErr(what string, err error) error {
	var pe *platform.Error
	if errors.As(err, &pe) {
		return err
	}
	return bad("The " + what + " of the export could not be loaded: " + err.Error())
}
