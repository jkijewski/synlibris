package importer

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Existing is a row whose identifier is already in the library.
type Existing struct {
	Row    int    `json:"row"`
	ItemID string `json:"item_id"`
	Title  string `json:"title"`
}

// Lookuper is the part of the lookup service the import uses.
type Lookuper interface {
	Lookup(ctx context.Context, raw string) (*lookup.Result, error)
	Search(ctx context.Context, q lookup.SearchQuery) ([]lookup.Record, []lookup.Attempt, error)
}

// Problem is a row that needs a look (IMP-050).
type Problem struct {
	Row        int    `json:"row"`
	Title      string `json:"title"`
	Value      string `json:"value,omitempty"`
	Problem    string `json:"problem"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Preview is the dry run (IMP-020, IMP-030).
type Preview struct {
	Token      string            `json:"token"`
	FileName   string            `json:"file_name"`
	Format     string            `json:"format"`
	Header     []string          `json:"header"`
	Mapping    map[string]string `json:"mapping"`
	Fields     []string          `json:"fields"`
	Total      int               `json:"total"`
	Rows       []Row             `json:"rows"` // first 10
	New        int               `json:"new"`
	NoISBN     int               `json:"no_isbn"`
	Existing   []Existing        `json:"existing"`
	Duplicates [][]int           `json:"duplicates"` // groups of row numbers
	Problems   []Problem         `json:"problems"`
	Skipped    []Skipped         `json:"skipped"` // rows not imported: want-to-read books, Libib's games
	Loans      int               `json:"loans"`   // lent or borrowed copies whose loans are recreated
}

// Skipped is a row the import leaves out.
type Skipped struct {
	Row    int    `json:"row"`
	Title  string `json:"title"`
	Reason string `json:"reason"` // to_read, game
}

// Decisions for the dry-run groups (IMP-030).
type Decisions struct {
	Existing    string `json:"existing"`     // skip (default) | copy | fill (fill the item's empty fields from the file)
	Duplicates  string `json:"duplicates"`   // copies (default) | one
	Problems    string `json:"problems"`     // import (default) | skip
	AcceptFixes []int  `json:"accept_fixes"` // rows whose suggested ISBN is taken
}

type upload struct {
	name    string
	format  string
	table   *Table
	user    string
	created time.Time
}

// Service runs imports.
type Service struct {
	DB      *storage.DB
	Clock   platform.Clock
	Catalog *catalog.Service
	Lookup  Lookuper
	Loans   Loans
	Jobs    interface {
		EnqueueTx(ctx context.Context, tx *sql.Tx, kind string, payload any) error
		Enqueue(ctx context.Context, kind string, payload any) error
		DropQueuedTx(ctx context.Context, tx *sql.Tx, kind, field, value string) error
		Wake()
	}

	mu      sync.Mutex
	uploads map[string]*upload
}

// Upload keeps a parsed file for an hour so the owner can map and decide.
func (s *Service) Upload(ctx context.Context, a identity.Actor, name string, b []byte) (*Preview, error) {
	if !a.IsOwner() {
		return nil, platform.Forbidden("Only the owner imports.")
	}
	if len(b) > MaxFileBytes {
		return nil, platform.Invalid("too_large", "Import files can be at most 50 MB.")
	}
	var t *Table
	var err error
	if low := strings.ToLower(name); strings.HasSuffix(low, ".xlsx") || strings.HasSuffix(low, ".xls") || strings.HasPrefix(string(b), "PK\x03\x04") {
		t, err = ParseXLSX(b)
	} else {
		t, err = ParseCSV(b)
	}
	if err != nil {
		return nil, err
	}
	format, mapping := DetectMapping(t, name)
	tok := platform.NewID()
	s.mu.Lock()
	if s.uploads == nil {
		s.uploads = map[string]*upload{}
	}
	now := s.Clock.Now()
	for k, u := range s.uploads {
		if now.Sub(u.created) > time.Hour {
			delete(s.uploads, k)
		}
	}
	s.uploads[tok] = &upload{name: name, format: format, table: t, user: a.UserID, created: now}
	s.mu.Unlock()
	return s.preview(ctx, tok, name, format, t, mapping)
}

func (s *Service) get(a identity.Actor, tok string) (*upload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.uploads[tok]
	if u == nil || u.user != a.UserID || s.Clock.Now().Sub(u.created) > time.Hour {
		return nil, platform.NotFound("The uploaded file has expired; upload it again.")
	}
	return u, nil
}

// Remap previews with the owner's mapping.
func (s *Service) Remap(ctx context.Context, a identity.Actor, tok string, mapping map[string]string) (*Preview, error) {
	u, err := s.get(a, tok)
	if err != nil {
		return nil, err
	}
	if err := ValidateMapping(u.table.Header, mapping); err != nil {
		return nil, err
	}
	return s.preview(ctx, tok, u.name, u.format, u.table, mapping)
}

func (s *Service) preview(ctx context.Context, tok, name, format string, t *Table, mapping map[string]string) (*Preview, error) {
	all := Build(t, mapping, format)
	p := &Preview{Token: tok, FileName: name, Format: format, Header: t.Header, Mapping: mapping, Fields: Fields,
		Existing: []Existing{}, Duplicates: [][]int{}, Problems: []Problem{}, Skipped: []Skipped{}}
	var rows []Row
	for _, r := range all {
		if r.Skip != "" {
			p.Skipped = append(p.Skipped, Skipped{Row: r.N, Title: r.Title, Reason: r.Skip})
			continue
		}
		rows = append(rows, r)
	}
	p.Total = len(rows)
	p.Rows = rows[:min(10, len(rows))]
	existing, err := s.existing(ctx, rows)
	if err != nil {
		return nil, err
	}
	groups := map[string][]int{}
	var order []string
	for _, r := range rows {
		if e, ok := existing[r.N]; ok {
			p.Existing = append(p.Existing, e)
		}
		if r.Problem != "" {
			p.Problems = append(p.Problems, Problem{Row: r.N, Title: r.Title, Value: r.ISBNRaw, Problem: r.Problem, Suggestion: r.Suggestion})
		}
		if r.ISBN == "" {
			p.NoISBN++
		}
		if r.Copy.Status == catalog.StatusLentOut || r.Copy.Status == catalog.StatusBorrowed {
			p.Loans++
		}
		k := r.key()
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r.N)
	}
	for _, k := range order {
		// rows of one item in a SynLibris file are its copies, not duplicates
		if len(groups[k]) > 1 && !strings.HasPrefix(k, "id:") {
			p.Duplicates = append(p.Duplicates, groups[k])
		}
	}
	p.New = len(rows) - len(p.Existing)
	return p, nil
}

// existing finds rows whose code is already in the library.
func (s *Service) existing(ctx context.Context, rows []Row) (map[int]Existing, error) {
	out := map[int]Existing{}
	for _, r := range rows {
		if r.fileItem != "" {
			// our own export read back into the same library: the item by its id
			title, ok, err := s.Catalog.LiveTitle(ctx, r.fileItem)
			if err != nil {
				return nil, err
			}
			if ok {
				out[r.N] = Existing{Row: r.N, ItemID: r.fileItem, Title: title}
				continue
			}
		}
		if r.code == nil {
			continue
		}
		forms := r.code.Forms()
		if len(forms) == 0 {
			continue
		}
		var e Existing
		var found bool
		var err error
		e.ItemID, e.Title, found, err = s.Catalog.LiveByCode(ctx, forms)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		e.Row = r.N
		out[r.N] = e
	}
	return out, nil
}
