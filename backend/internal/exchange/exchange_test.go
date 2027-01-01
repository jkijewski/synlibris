package exchange_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/app"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/exchange"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lending"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/wish"
)

// dueDay is the return date of the test loan: always ahead, because the
// server refuses a date in the past.
var dueDay = time.Now().AddDate(0, 2, 0).Format("2006-01-02")

type fixture struct {
	a      *app.App
	owner  identity.Actor
	member identity.Actor
	book   string
	film   string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := app.New(ctx, app.Config{DataDir: t.TempDir(), VarDir: t.TempDir()}, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	if err := a.Identity.SetOwner(ctx, "Ada", "long enough password"); err != nil {
		t.Fatal(err)
	}
	us, _ := a.Identity.ListUsers(ctx)
	f := &fixture{a: a, owner: identity.Actor{UserID: us[0].ID, Role: identity.RoleOwner, Name: "Ada"}}
	name := "Anna"
	m, err := a.Identity.CreateUser(ctx, identity.UserInput{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	f.member = identity.Actor{UserID: m.ID, Role: identity.RoleMember, Name: "Anna"}
	price := 39.9
	notes := "signed by the author"
	b, err := a.Catalog.Create(ctx, f.owner, catalog.ItemInput{MediaType: "book", Title: "Lalka", Subtitle: "powieść", Publisher: "PIW", PublishedYear: 1972,
		Language: "pol", Pages: 650, Extra: json.RawMessage(`{"subjects":["Powieść polska"],"place":"Warszawa"}`),
		Contributors: []catalog.Contributor{{Name: "Bolesław Prus", Role: "author"}, {Name: "Jan Kowalski", Role: "illustrator"}},
		Identifiers:  []catalog.Identifier{{Kind: "isbn13", Value: "9788306012345"}},
		FieldSources: []catalog.FieldSource{{Field: "title", Provider: "bn"}},
		Copy:         &catalog.CopyInput{PurchasePrice: &price, Notes: &notes}})
	if err != nil {
		t.Fatal(err)
	}
	f.book = b.ID
	fl, err := a.Catalog.Create(ctx, f.member, catalog.ItemInput{MediaType: "dvd", Title: "Rejs", PublishedYear: 1970, Runtime: 69,
		Contributors: []catalog.Contributor{{Name: "Marek Piwowski", Role: "director"}},
		Identifiers:  []catalog.Identifier{{Kind: "ean", Value: "5905116011234"}}})
	if err != nil {
		t.Fatal(err)
	}
	f.film = fl.ID
	gone, err := a.Catalog.Create(ctx, f.owner, catalog.ItemInput{MediaType: "book", Title: "Deleted one"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Catalog.Delete(ctx, f.owner, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Catalog.SetMarks(ctx, f.owner, f.book, catalog.Marks{Status: "read", Rating: 4, FinishedOn: "2026-11-30", Favourite: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Catalog.SetMarks(ctx, f.member, f.book, catalog.Marks{Status: "partly", Note: "chapter 3"}); err != nil {
		t.Fatal(err)
	}
	fname, phone := "Ola Nowak", "+48 600 000 000"
	if _, err := a.Lending.Create(ctx, f.member, lending.NewInput{Direction: "out", ItemID: f.book, Friend: &lending.FriendInput{Name: &fname, Phone: &phone}, Due: dueDay}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Wish.Add(ctx, f.member, wish.Input{Item: catalog.ItemInput{MediaType: "book", Title: "Faraon",
		Contributors: []catalog.Contributor{{Name: "Bolesław Prus", Role: "author"}}, Identifiers: []catalog.Identifier{{Kind: "isbn13", Value: "9788373271234"}}},
		Note: "the green edition", Price: "45 zł"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Lookup.SetCredential(ctx, "discogs", "discogs-token-1234"); err != nil {
		t.Fatal(err)
	}
	return f
}

func exportZip(t *testing.T, f *fixture, opt exchange.Options) (raw []byte, files map[string][]byte) {
	t.Helper()
	var buf bytes.Buffer
	if err := f.a.Exchange.WriteZip(context.Background(), f.owner, &buf, opt); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files = map[string][]byte{}
	for _, zf := range zr.File {
		rc, _ := zf.Open()
		files[zf.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	return buf.Bytes(), files
}

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// spec: EXP-010 (full JSON export), EXP-020 (versioned schema shipped in every export)
func TestExportHasEverythingAndMatchesItsSchema(t *testing.T) {
	f := setup(t)
	_, files := exportZip(t, f, exchange.Options{})
	for _, n := range []string{"library.json", "history.ndjson", "schema.json", "README.txt"} {
		if len(files[n]) == 0 {
			t.Fatalf("%s missing from the export", n)
		}
	}
	if !bytes.Equal(files["schema.json"], exchange.Schema) {
		t.Error("schema.json in the zip is not the shipped schema")
	}
	if !bytes.HasPrefix(files["library.json"], []byte("{\n  \"format\": \"synlibris\",\n  \"schema_version\": 1,\n  \"exported_at\"")) {
		t.Errorf("library.json does not start with format, schema_version, exported_at: %.80s", files["library.json"])
	}
	lib := decode(t, files["library.json"])
	schema := decode(t, exchange.Schema)
	for _, e := range validate(schema, lib, schema, "$") {
		t.Error(e)
	}
	c := lib["contents"].(map[string]any)
	want := map[string]float64{"items": 2, "copies": 2, "friends": 1, "loans": 1, "wishes": 1, "deleted_items": 1, "accounts": 2}
	for k, v := range want {
		if c[k] != v {
			t.Errorf("contents.%s = %v, want %v", k, c[k], v)
		}
	}
	if _, ok := lib["api_keys"]; ok {
		t.Error("API keys exported without being asked for")
	}
	if strings.Contains(string(files["library.json"]), "password") || strings.Contains(string(files["library.json"]), "discogs-token") {
		t.Error("library.json holds a password hash or a key")
	}
	// friends' details are exported in full
	fr := lib["friends"].([]any)[0].(map[string]any)
	if fr["name"] != "Ola Nowak" || fr["phone"] != "+48 600 000 000" {
		t.Errorf("friend = %v", fr)
	}
	// everyone's wishlist is in the owner's export
	w := lib["wishlist"].([]any)[0].(map[string]any)
	if w["user_id"] != f.member.UserID || w["price"] != "45 zł" {
		t.Errorf("wish = %v", w)
	}
	// history: a header line, then one change per line, each a valid change
	lines := strings.Split(strings.TrimSpace(string(files["history.ndjson"])), "\n")
	head := decode(t, []byte(lines[0]))
	for _, e := range validate(schema, head, schema["$defs"].(map[string]any)["historyHeader"].(map[string]any), "history[0]") {
		t.Error(e)
	}
	if int(head["changes"].(float64)) != len(lines)-1 || len(lines) < 6 {
		t.Errorf("history: header says %v changes, %d lines", head["changes"], len(lines)-1)
	}
	for i, l := range lines[1:] {
		for _, e := range validate(schema, decode(t, []byte(l)), schema["$defs"].(map[string]any)["change"].(map[string]any), fmt.Sprintf("history[%d]", i+1)) {
			t.Error(e)
		}
	}
}

// spec: EXP-140 (API keys only when asked for)
func TestExportWithAPIKeys(t *testing.T) {
	f := setup(t)
	_, files := exportZip(t, f, exchange.Options{APIKeys: true})
	keys, _ := decode(t, files["library.json"])["api_keys"].([]any)
	if len(keys) != 1 || keys[0].(map[string]any)["key"] != "discogs-token-1234" {
		t.Errorf("api_keys = %v", keys)
	}
}

func normal(t *testing.T, b []byte) map[string]any {
	m := decode(t, b)
	delete(m, "exported_at")
	return m
}

// spec: EXP-010 (round trip), EXP-120 (import into an empty library), EXP-130 (clear all data)
func TestClearThenImportGivesTheSameLibrary(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	raw, before := exportZip(t, f, exchange.Options{APIKeys: true})

	if _, err := f.a.Exchange.Import(ctx, f.owner, raw, false); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("import into a full library: err = %v, want conflict", err)
	}
	if _, err := f.a.Exchange.Clear(ctx, f.owner, "delete"); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("clear without DELETE: err = %v", err)
	}
	if _, err := f.a.Exchange.Clear(ctx, f.member, "DELETE"); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("clear by a member: err = %v", err)
	}
	cl, err := f.a.Exchange.Clear(ctx, f.owner, "DELETE")
	if err != nil {
		t.Fatal(err)
	}
	if cl.Contents.Items != 2 || !strings.HasSuffix(cl.Backup, "-before-clear.db") {
		t.Errorf("cleared = %+v", cl)
	}
	if _, err := os.Stat(filepath.Join(f.a.Cfg.BackupDir(), cl.Backup)); err != nil {
		t.Errorf("no checked copy before clearing: %v", err)
	}
	if n, _ := f.a.Catalog.CountLive(ctx); n != 0 {
		t.Fatalf("%d items left after clear", n)
	}
	if us, _ := f.a.Identity.ListUsers(ctx); len(us) != 2 {
		t.Errorf("accounts after clear = %d, want 2 (accounts stay)", len(us))
	}
	_, empty := exportZip(t, f, exchange.Options{})
	if lines := strings.Count(string(empty["history.ndjson"]), "\n"); lines != 1 {
		t.Errorf("history after clear has %d lines, want only the header", lines)
	}

	ch, err := f.a.Exchange.Import(ctx, f.owner, raw, true)
	if err != nil || !ch.Empty || ch.Imported || ch.Contents.Items != 2 || ch.Contents.Changes == 0 {
		t.Fatalf("dry run = %+v, %v", ch, err)
	}
	ch, err = f.a.Exchange.Import(ctx, f.owner, raw, false)
	if err != nil || !ch.Imported || ch.KeysImported != 1 {
		t.Fatalf("import = %+v, %v", ch, err)
	}
	_, after := exportZip(t, f, exchange.Options{APIKeys: true})
	if b, a := normal(t, before["library.json"]), normal(t, after["library.json"]); !reflect.DeepEqual(b, a) {
		bj, _ := json.MarshalIndent(b, "", " ")
		aj, _ := json.MarshalIndent(a, "", " ")
		t.Errorf("library differs after the round trip:\nbefore %s\nafter  %s", bj, aj)
	}
	hb := strings.SplitN(string(before["history.ndjson"]), "\n", 2)[1]
	ha := strings.SplitN(string(after["history.ndjson"]), "\n", 2)[1]
	if hb != ha {
		t.Errorf("history differs after the round trip")
	}
	// the imported library works: search finds the book, the item reads back
	res, err := f.a.Catalog.List(ctx, f.owner, catalog.ListQuery{Q: "lalka"})
	if err != nil || len(res.Items) != 1 || res.Items[0].ID != f.book {
		t.Errorf("search after import = %+v, %v", res, err)
	}
	it, err := f.a.Catalog.Get(ctx, f.owner, f.book)
	if err != nil || it.MyMarks == nil || it.MyMarks.Rating != 4 {
		t.Errorf("item after import = %+v, %v", it, err)
	}
}

// spec: EXP-120 (the export's owner becomes this NAS's owner; members keep their ids)
func TestImportOnAnotherNAS(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	raw, _ := exportZip(t, f, exchange.Options{})

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	b, err := app.New(ctx, app.Config{DataDir: t.TempDir(), VarDir: t.TempDir()}, log)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.Identity.SetOwner(ctx, "Ada", "another long password"); err != nil {
		t.Fatal(err)
	}
	us, _ := b.Identity.ListUsers(ctx)
	owner := identity.Actor{UserID: us[0].ID, Role: identity.RoleOwner}
	// library.json alone (no history) is accepted too
	_, files := exportZip(t, f, exchange.Options{})
	if _, err := b.Exchange.Import(ctx, owner, files["library.json"], true); err != nil {
		t.Fatalf("library.json alone: %v", err)
	}
	if _, err := b.Exchange.Import(ctx, owner, raw, false); err != nil {
		t.Fatal(err)
	}
	it, err := b.Catalog.Get(ctx, owner, f.book)
	if err != nil || it.MyMarks == nil || it.MyMarks.Rating != 4 || it.CreatedBy != us[0].ID && it.CreatedBy != "Ada" {
		t.Fatalf("book on the new NAS = %+v, %v", it, err)
	}
	us, _ = b.Identity.ListUsers(ctx)
	if len(us) != 2 || us[1].ID != f.member.UserID || us[1].Devices != 0 {
		t.Errorf("accounts on the new NAS = %+v", us)
	}
	ws, err := b.Wish.List(ctx, identity.Actor{UserID: f.member.UserID, Role: identity.RoleMember}, false)
	if err != nil || len(ws) != 1 {
		t.Errorf("member's wishlist on the new NAS = %v, %v", ws, err)
	}
}

func TestImportRefusesOtherFiles(t *testing.T) {
	f := setup(t)
	for name, body := range map[string]string{
		"not json":     "Title,Author\nLalka,Prus\n",
		"other format": `{"format":"libib","schema_version":1}`,
		"newer":        `{"format":"synlibris","schema_version":99}`,
	} {
		if _, err := f.a.Exchange.Import(context.Background(), f.owner, []byte(body), true); !errors.Is(err, platform.ErrInvalid) {
			t.Errorf("%s: err = %v, want invalid", name, err)
		}
	}
}

func table(t *testing.T, f *fixture, format string) [][]string {
	t.Helper()
	var buf bytes.Buffer
	if err := f.a.Exchange.WriteTable(context.Background(), f.owner, &buf, format); err != nil {
		t.Fatal(err)
	}
	b := bytes.TrimPrefix(buf.Bytes(), []byte("\uFEFF"))
	if format == exchange.TableCSV && len(b) == buf.Len() {
		t.Error("the spreadsheet CSV has no BOM")
	}
	if format != exchange.TableCSV && len(b) != buf.Len() {
		t.Errorf("%s has a BOM", format)
	}
	rows, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func col(rows [][]string, row int, name string) string {
	for i, h := range rows[0] {
		if h == name {
			return rows[row][i]
		}
	}
	return "<no column " + name + ">"
}

// spec: EXP-040 (CSV/XLSX one row per copy, Goodreads), EXP-150 (My Library, Libib, StoryGraph)
func TestTableFormats(t *testing.T) {
	f := setup(t)
	rows := table(t, f, exchange.TableCSV)
	if len(rows) != 3 { // header + 2 live copies (the deleted item is left out)
		t.Fatalf("csv rows = %d", len(rows))
	}
	r := 1
	if col(rows, 1, "Title") != "Lalka" {
		r = 2
	}
	for k, v := range map[string]string{"Title": "Lalka", "Authors / artists / directors": "Bolesław Prus", "Other people": "Jan Kowalski (illustrator)",
		"ISBN-13": "9788306012345", "Status": "lent out", "Lent to / borrowed from": "Ola Nowak", "Due": dueDay, "Purchase price": "39.9",
		"Media type": "Book", "Copy notes": "signed by the author"} {
		if got := col(rows, r, k); got != v {
			t.Errorf("csv %s = %q, want %q", k, got, v)
		}
	}

	gr := table(t, f, exchange.TableGoodreads)
	if len(gr) != 2 || col(gr, 1, "ISBN13") != "9788306012345" || col(gr, 1, "My Rating") != "4" || col(gr, 1, "Exclusive Shelf") != "read" ||
		col(gr, 1, "Date Read") != "2026/11/30" || col(gr, 1, "Title") != "Lalka: powieść" || col(gr, 1, "Owned Copies") != "1" {
		t.Errorf("goodreads = %q", gr)
	}
	if gr[0][0] != "Book Id" || len(gr[0]) != 24 || col(gr, 1, "Author l-f") != "Prus, Bolesław" || col(gr, 1, "Date Added") == "" || col(gr, 1, "Read Count") != "1" {
		t.Errorf("goodreads columns = %q", gr)
	}
	sg := table(t, f, exchange.TableStoryGraph)
	if strings.Join(sg[0], ",") != strings.Join(gr[0], ",") || col(sg, 1, "ISBN13") != "9788306012345" || col(sg, 1, "Exclusive Shelf") != "read" {
		t.Errorf("storygraph = %q", sg)
	}
	ml := table(t, f, exchange.TableMyLibPL)
	if len(ml) != 2 || ml[0][0] != "Tytuł" || col(ml, 1, "Przeczytane") != "Tak" || col(ml, 1, "Kategorie") != "Powieść polska" {
		t.Errorf("my library = %q", ml)
	}
	if en := table(t, f, exchange.TableMyLibrary); en[0][0] != "Title" || col(en, 1, "Read") != "Yes" {
		t.Errorf("my library (English) = %q", en)
	}
	lb := table(t, f, exchange.TableLibib)
	if len(lb) != 3 {
		t.Fatalf("libib rows = %d", len(lb))
	}
	types := map[string]bool{col(lb, 1, "item_type"): true, col(lb, 2, "item_type"): true}
	if !types["book"] || !types["movie"] {
		t.Errorf("libib item types = %v", types)
	}

	var buf bytes.Buffer
	if err := f.a.Exchange.WriteTable(context.Background(), f.owner, &buf, exchange.TableXLSX); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var sheet []byte
	for _, zf := range zr.File {
		rc, _ := zf.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if zf.Name == "xl/worksheets/sheet1.xml" {
			sheet = b
		}
	}
	if !bytes.Contains(sheet, []byte(`<t xml:space="preserve">Bolesław Prus</t>`)) || !bytes.Contains(sheet, []byte(`<v>650</v>`)) {
		t.Errorf("xlsx sheet lacks the book: %.300s", sheet)
	}
	if err := f.a.Exchange.WriteTable(context.Background(), f.member, &buf, exchange.TableCSV); !errors.Is(err, platform.ErrForbidden) {
		t.Errorf("member export: err = %v", err)
	}
}

// validate checks v against the subset of JSON Schema that schema.json
// uses: $ref to #/$defs, type, const, enum, required, properties, items,
// pattern, minimum and maximum.
func validate(doc map[string]any, v any, s map[string]any, at string) []string {
	for {
		ref, ok := s["$ref"].(string)
		if !ok {
			break
		}
		s = doc["$defs"].(map[string]any)[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
	}
	var errs []string
	if c, ok := s["const"]; ok && !reflect.DeepEqual(c, v) {
		errs = append(errs, fmt.Sprintf("%s: %v is not %v", at, v, c))
	}
	if e, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range e {
			found = found || reflect.DeepEqual(x, v)
		}
		if !found {
			errs = append(errs, fmt.Sprintf("%s: %v not in %v", at, v, e))
		}
	}
	if ty, ok := s["type"].(string); ok {
		got := ""
		switch x := v.(type) {
		case string:
			got = "string"
		case bool:
			got = "boolean"
		case float64:
			got = "number"
			if ty == "integer" && x == float64(int64(x)) {
				got = "integer"
			}
		case []any:
			got = "array"
		case map[string]any:
			got = "object"
		}
		if got != ty {
			return append(errs, fmt.Sprintf("%s: %s, want %s", at, got, ty))
		}
	}
	if p, ok := s["pattern"].(string); ok {
		if str, _ := v.(string); !regexp.MustCompile(p).MatchString(str) {
			errs = append(errs, fmt.Sprintf("%s: %q does not match %s", at, str, p))
		}
	}
	if n, ok := v.(float64); ok {
		if m, ok := s["minimum"].(float64); ok && n < m {
			errs = append(errs, fmt.Sprintf("%s: %v < %v", at, n, m))
		}
		if m, ok := s["maximum"].(float64); ok && n > m {
			errs = append(errs, fmt.Sprintf("%s: %v > %v", at, n, m))
		}
	}
	if obj, ok := v.(map[string]any); ok {
		for _, r := range asList(s["required"]) {
			if _, ok := obj[r.(string)]; !ok {
				errs = append(errs, fmt.Sprintf("%s: %s missing", at, r))
			}
		}
		props, _ := s["properties"].(map[string]any)
		for k, x := range obj {
			if ps, ok := props[k].(map[string]any); ok {
				errs = append(errs, validate(doc, x, ps, at+"."+k)...)
			}
		}
	}
	if arr, ok := v.([]any); ok {
		if is, ok := s["items"].(map[string]any); ok {
			for i, x := range arr {
				errs = append(errs, validate(doc, x, is, fmt.Sprintf("%s[%d]", at, i))...)
			}
		}
	}
	return errs
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}
