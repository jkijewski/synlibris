package exchange_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/app"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/exchange"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/importer"
	"github.com/jkijewski/synlibris/backend/internal/lending"
)

// emptyNAS is a second library with only its owner.
func emptyNAS(t *testing.T) (*app.App, identity.Actor) {
	t.Helper()
	ctx := context.Background()
	a, err := app.New(ctx, app.Config{DataDir: t.TempDir(), VarDir: t.TempDir()}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	if err := a.Identity.SetOwner(ctx, "Ewa", "long enough password"); err != nil {
		t.Fatal(err)
	}
	us, _ := a.Identity.ListUsers(ctx)
	return a, identity.Actor{UserID: us[0].ID, Role: identity.RoleOwner, Name: "Ewa"}
}

func export(t *testing.T, f *fixture, format string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := f.a.Exchange.WriteTable(context.Background(), f.owner, &buf, format); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Every table format SynLibris exports is read back by the importer
// (IMP-010: imports from the same formats as exports).
// spec: IMP-010, IMP-030
func TestEveryExportFormatImportsBack(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	names := map[string]string{exchange.TableCSV: "synlibris.csv", exchange.TableXLSX: "synlibris.xlsx", exchange.TableGoodreads: "goodreads.csv",
		exchange.TableStoryGraph: "storygraph.csv", exchange.TableMyLibrary: "mylibrary.csv", exchange.TableMyLibPL: "mylibrary.csv", exchange.TableLibib: "libib.csv"}
	want := map[string]string{exchange.TableCSV: "synlibris", exchange.TableXLSX: "synlibris", exchange.TableGoodreads: "goodreads",
		exchange.TableStoryGraph: "goodreads", exchange.TableMyLibrary: "mylibrary", exchange.TableMyLibPL: "mylibrary", exchange.TableLibib: "libib"}
	for format, name := range names {
		t.Run(format, func(t *testing.T) {
			b, me := emptyNAS(t)
			p, err := b.Import.Upload(ctx, me, name, export(t, f, format))
			if err != nil {
				t.Fatal(err)
			}
			if p.Format != want[format] {
				t.Errorf("format = %s, want %s", p.Format, want[format])
			}
			batch, err := b.Import.Commit(ctx, me, p.Token, nil, importer.Decisions{})
			if err != nil {
				t.Fatal(err)
			}
			items, err := b.Catalog.List(ctx, me, catalog.ListQuery{Status: "all", Limit: 50})
			if err != nil {
				t.Fatal(err)
			}
			var book *catalog.Item
			for _, s := range items.Items {
				if s.Title == "Lalka" {
					book, _ = b.Catalog.Get(ctx, me, s.ID)
				}
			}
			if book == nil {
				t.Fatalf("Lalka not imported (%d items)", len(items.Items))
			}
			// the fixture's ISBN has a wrong check digit: it is kept as imported
			isbn := ""
			for _, id := range book.Identifiers {
				if id.Kind == "isbn13" {
					isbn = id.Value
				}
			}
			if isbn == "" && bytes.Contains(book.Extra, []byte(`"import_isbn":"9788306012345"`)) {
				isbn = "9788306012345"
			}
			if isbn != "9788306012345" || book.Contributors[0].Name != "Bolesław Prus" || book.Subtitle != "powieść" {
				t.Errorf("Lalka = %+v", book)
			}
			switch format {
			case exchange.TableCSV, exchange.TableXLSX, exchange.TableLibib:
				if batch.Items != 2 {
					t.Errorf("items = %d, want the book and the film", batch.Items)
				}
			default:
				if batch.Items != 1 {
					t.Errorf("items = %d, want the book only", batch.Items)
				}
			}
			switch format {
			case exchange.TableCSV, exchange.TableXLSX:
				// the copy is lent to Ola Nowak: the loan and the friend come along
				if batch.Loans != 1 || len(book.Copies) != 1 || book.Copies[0].Status != catalog.StatusLentOut {
					t.Errorf("loans = %d, copies = %+v", batch.Loans, book.Copies)
				}
				if c := book.Copies[0]; c.PurchasePrice == nil || *c.PurchasePrice != 39.9 || c.Notes != "signed by the author" {
					t.Errorf("copy details = %+v", c)
				}
				if len(book.Contributors) != 2 || book.Contributors[1].Role != "illustrator" {
					t.Errorf("other people = %+v", book.Contributors)
				}
				loans, _ := b.Lending.List(ctx, me, lendingQuery())
				if len(loans) != 1 || loans[0].FriendName != "Ola Nowak" || loans[0].DueOn != "2026-12-31" {
					t.Errorf("loans = %+v", loans)
				}
				// Undo takes the loan and the friend it added away too
				if _, err := b.Import.Undo(ctx, me, batch.ID); err != nil {
					t.Fatal(err)
				}
				if loans, _ := b.Lending.List(ctx, me, lendingQuery()); len(loans) != 0 {
					t.Errorf("loans after undo = %+v", loans)
				}
				if fr, _ := b.Lending.Friends(ctx, me, "", 10); len(fr) != 0 {
					t.Errorf("friends after undo = %+v", fr)
				}
			case exchange.TableGoodreads, exchange.TableStoryGraph, exchange.TableMyLibrary, exchange.TableMyLibPL:
				// the exporter's own marks become the importing owner's
				if book.MyMarks == nil || book.MyMarks.Status != "read" {
					t.Errorf("marks = %+v", book.MyMarks)
				}
				if format == exchange.TableGoodreads && (book.MyMarks.Rating != 4 || book.MyMarks.FinishedOn != "2026-11-30") {
					t.Errorf("goodreads marks = %+v", book.MyMarks)
				}
			}
		})
	}
}

// Reading back our own spreadsheet into the same library finds every item
// by its id; "fill empty fields" fills only what is empty.
// spec: IMP-030
func TestReimportFillsEmptyFields(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	file := export(t, f, exchange.TableCSV)
	it, _ := f.a.Catalog.Get(ctx, f.owner, f.book)
	empty, pages := "", 0
	if _, err := f.a.Catalog.Update(ctx, f.owner, f.book, it.Version, catalog.ItemPatch{Publisher: &empty, Pages: &pages}); err != nil {
		t.Fatal(err)
	}
	p, err := f.a.Import.Upload(ctx, f.owner, "synlibris.csv", file)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Existing) != 2 || p.New != 0 || len(p.Duplicates) != 0 {
		t.Fatalf("existing = %+v, new = %d, duplicates = %v", p.Existing, p.New, p.Duplicates)
	}
	b, err := f.a.Import.Commit(ctx, f.owner, p.Token, nil, importer.Decisions{Existing: "fill"})
	if err != nil {
		t.Fatal(err)
	}
	it, _ = f.a.Catalog.Get(ctx, f.owner, f.book)
	if b.Filled != 1 || b.Items != 0 || it.Publisher != "PIW" || it.Pages != 650 || it.Title != "Lalka" || len(it.Copies) != 1 {
		t.Errorf("filled = %d, item = %+v", b.Filled, it)
	}
}

func lendingQuery() lending.Query { return lending.Query{State: "open"} }

// Titles that a spreadsheet would run as a formula are guarded in our CSV
// only, and come back unchanged.
// spec: EXP-040, IMP-010
func TestFormulaTitlesStayText(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	const title = `=HYPERLINK("https://example.org","Lalka")`
	if _, err := f.a.Catalog.Create(ctx, f.owner, catalog.ItemInput{MediaType: "book", Title: title}); err != nil {
		t.Fatal(err)
	}
	titles := func(format string) string {
		s := ""
		for i, r := range table(t, f, format) {
			if i > 0 {
				s += r[0] + "|" + col(table(t, f, format), i, "Title") + "\n"
			}
		}
		return s
	}
	if s := titles(exchange.TableCSV); !strings.Contains(s, "'"+title) {
		t.Errorf("spreadsheet CSV: %s", s)
	}
	if s := titles(exchange.TableGoodreads); !strings.Contains(s, title) || strings.Contains(s, "'"+title) {
		t.Errorf("Goodreads CSV: %s", s)
	}
	for format, name := range map[string]string{exchange.TableCSV: "synlibris.csv", exchange.TableXLSX: "synlibris.xlsx"} {
		b, me := emptyNAS(t)
		p, err := b.Import.Upload(ctx, me, name, export(t, f, format))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.Import.Commit(ctx, me, p.Token, nil, importer.Decisions{}); err != nil {
			t.Fatal(err)
		}
		items, err := b.Catalog.List(ctx, me, catalog.ListQuery{Status: "all", Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, it := range items.Items {
			found = found || it.Title == title
		}
		if !found {
			t.Errorf("%s: the title did not come back unchanged: %+v", format, items.Items)
		}
	}
}

// spec: EXP-120, NFR-060
func TestExportsThatUnpackHugeAreRefused(t *testing.T) {
	zipOf := func(library string, history int) []byte {
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		w, _ := zw.Create("library.json")
		_, _ = io.WriteString(w, library)
		if history > 0 {
			h, _ := zw.Create("history.ndjson")
			for block := bytes.Repeat([]byte(" "), 1<<20); history > 0; history -= len(block) {
				_, _ = h.Write(block)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	const head = `{"format":"synlibris","schema_version":1,`
	for name, file := range map[string][]byte{
		"many values":  zipOf(head+`"items":[`+strings.Repeat("{},", 3_000_000)+`{}]}`, 0),
		"long library": zipOf(head+strings.Repeat(" ", 65<<20)+`"items":[]}`, 0),
		"long history": zipOf(head+`"items":[]}`, 101<<20),
	} {
		if _, err := exchange.Parse(file); err == nil || !strings.Contains(err.Error(), "too large") {
			t.Errorf("%s (%d bytes): %v", name, len(file), err)
		}
	}
}
