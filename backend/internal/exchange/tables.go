package exchange

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Table formats (EXP-040, EXP-150): always the whole library (no filtered
// export).
const (
	TableCSV        = "csv"          // one row per copy, UTF-8 with BOM (Excel opens it right)
	TableXLSX       = "xlsx"         // the same as an Excel workbook
	TableGoodreads  = "goodreads"    // books, Goodreads' export columns (Goodreads imports them)
	TableStoryGraph = "storygraph"   // books, the same columns as The StoryGraph's import template
	TableMyLibrary  = "mylibrary"    // books, My Library's CSV columns (English headers)
	TableMyLibPL    = "mylibrary-pl" // the same with Polish headers
	TableLibib      = "libib"        // every item, Libib's CSV columns
)

// Formats lists the table formats with their download names.
var Formats = map[string]string{
	TableCSV: "synlibris-copies-%s.csv", TableXLSX: "synlibris-copies-%s.xlsx", TableGoodreads: "synlibris-goodreads-%s.csv", TableStoryGraph: "synlibris-storygraph-%s.csv",
	TableMyLibrary: "synlibris-mylibrary-%s.csv", TableMyLibPL: "synlibris-mylibrary-%s.csv", TableLibib: "synlibris-libib-%s.csv",
}

// TableFileName is the download name of a table export.
func (s *Service) TableFileName(format string) string {
	return strings.Replace(Formats[format], "%s", s.Clock.Now().Format("2006-01-02"), 1)
}

// Table is a header and rows of cells (string, int64 or float64).
type Table struct {
	Header []string
	Rows   [][]any
}

// WriteTable writes the library in one of the table formats.
func (s *Service) WriteTable(ctx context.Context, a identity.Actor, w io.Writer, format string) error {
	if err := owner(a); err != nil {
		return err
	}
	if _, ok := Formats[format]; !ok {
		return platform.Invalid("bad_format", "Unknown export format.")
	}
	return s.snapshot(ctx, Options{}, func(l *Library, _ *sql.Tx) error {
		v := newView(l, a.UserID)
		var t Table
		switch format {
		case TableCSV, TableXLSX:
			t = v.copies()
		case TableGoodreads:
			t = v.goodreads(false)
		case TableStoryGraph:
			t = v.goodreads(true)
		case TableMyLibrary:
			t = v.myLibrary(false)
		case TableMyLibPL:
			t = v.myLibrary(true)
		case TableLibib:
			t = v.libib()
		}
		if format == TableXLSX {
			return writeXLSX(w, "Copies", t)
		}
		return writeCSV(w, t, format == TableCSV)
	})
}

// writeCSV writes a table. sheet: the file is meant for a spreadsheet (a
// byte-order mark, and texts that look like formulas are guarded); files for
// other library apps get the texts as they are.
func writeCSV(w io.Writer, t Table, sheet bool) error {
	if sheet {
		if _, err := io.WriteString(w, "\uFEFF"); err != nil {
			return err
		}
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(t.Header); err != nil {
		return err
	}
	rec := make([]string, len(t.Header))
	for _, r := range t.Rows {
		for i := range rec {
			rec[i] = ""
			if i < len(r) {
				rec[i] = cell(r[i])
				if _, text := r[i].(string); text && sheet {
					rec[i] = platform.SheetText(rec[i])
				}
			}
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "yes"
		}
		return ""
	}
	return ""
}

// view is the library arranged for the table formats.
type view struct {
	l        *Library
	me       string
	location map[string]string      // id → "Room / Shelf"
	friend   map[string]string      // id → name
	openLoan map[string]storage.Row // copy id → open loan
}

func newView(l *Library, me string) *view {
	v := &view{l: l, me: me, location: map[string]string{}, friend: map[string]string{}, openLoan: map[string]storage.Row{}}
	parent, name := map[string]string{}, map[string]string{}
	for _, r := range l.Locations {
		id := storage.Str(r, "id")
		parent[id], name[id] = storage.Str(r, "parent_id"), storage.Str(r, "name")
	}
	for id := range name {
		var parts []string
		for cur, n := id, 0; cur != "" && n < 10; cur, n = parent[cur], n+1 {
			parts = append([]string{name[cur]}, parts...)
		}
		v.location[id] = strings.Join(parts, " / ")
	}
	for _, f := range l.Friends {
		n := storage.Str(f, "name")
		if n == "" {
			n = "deleted contact"
		}
		v.friend[storage.Str(f, "id")] = n
	}
	for _, ln := range l.Loans {
		if storage.Str(ln, "returned_at") == "" {
			v.openLoan[storage.Str(ln, "copy_id")] = ln
		}
	}
	return v
}

// live items in title order
func (v *view) items(family mediatype.Family) []storage.Row {
	var out []storage.Row
	for _, it := range v.l.Items {
		if storage.Str(it, "deleted_at") != "" {
			continue
		}
		if family != "" && mediatype.FamilyOf(storage.Str(it, "media_type")) != family {
			continue
		}
		out = append(out, it)
	}
	return out
}

func liveCopies(it storage.Row) []storage.Row {
	var out []storage.Row
	for _, c := range list(it, "copies") {
		if storage.Str(c, "deleted_at") == "" {
			out = append(out, c)
		}
	}
	return out
}

func inLibrary(it storage.Row) int {
	n := 0
	for _, c := range liveCopies(it) {
		if s := storage.Str(c, "status"); s == "in_library" || s == "lent_out" {
			n++
		}
	}
	return n
}

// main roles name an item's makers; the others are listed with their role
var mainRoles = map[string]bool{"author": true, "artist": true, "director": true, "composer": true, "creator": true}

func people(it storage.Row) (makers []string, others []string) {
	cs := list(it, "contributors")
	sort.SliceStable(cs, func(i, j int) bool { return num(cs[i], "position") < num(cs[j], "position") })
	for _, c := range cs {
		n := storage.Str(c, "name")
		if mainRoles[storage.Str(c, "role")] {
			makers = append(makers, n)
		} else {
			others = append(others, n+" ("+storage.Str(c, "role")+")")
		}
	}
	if len(makers) == 0 && len(cs) > 0 { // nobody in a main role: the first person
		makers, others = []string{storage.Str(cs[0], "name")}, others[1:]
	}
	return
}

func codes(it storage.Row) map[string][]string {
	out := map[string][]string{}
	for _, c := range list(it, "identifiers") {
		k := storage.Str(c, "kind")
		out[k] = append(out[k], storage.Str(c, "value"))
	}
	return out
}

func first(m map[string][]string, kinds ...string) string {
	for _, k := range kinds {
		if len(m[k]) > 0 {
			return m[k][0]
		}
	}
	return ""
}

func num(r storage.Row, k string) int64 {
	switch x := r[k].(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	}
	return 0
}

func numCell(r storage.Row, k string) any {
	switch x := r[k].(type) {
	case int64, float64:
		return x
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		f, _ := x.Float64()
		return f
	}
	return ""
}

func fullTitle(it storage.Row) string {
	t := storage.Str(it, "title")
	if s := storage.Str(it, "subtitle"); s != "" {
		t += ": " + s
	}
	return t
}

func subjects(it storage.Row) []string {
	var ex struct {
		Subjects []string `json:"subjects"`
		Genres   []string `json:"genres"`
	}
	switch x := it["extra"].(type) {
	case json.RawMessage:
		_ = json.Unmarshal(x, &ex)
	}
	return append(ex.Genres, ex.Subjects...)
}

func (v *view) myMarks(it storage.Row) storage.Row {
	for _, m := range list(it, "marks") {
		if storage.Str(m, "user_id") == v.me {
			return m
		}
	}
	return storage.Row{}
}

var statusWords = map[string]string{"in_library": "in library", "lent_out": "lent out", "borrowed": "borrowed", "former": "former"}

// copies is the spreadsheet: one row per copy (EXP-040).
func (v *view) copies() Table {
	t := Table{Header: []string{"Title", "Subtitle", "Authors / artists / directors", "Other people", "Media type", "Publisher / label", "Year",
		"Language", "Edition", "Format", "Pages", "Runtime (min)", "Series", "No. in series", "ISBN-13", "ISBN-10", "EAN / UPC", "Catalogue number",
		"Other codes", "Status", "Left the library", "Left on", "Location", "Condition", "Purchase date", "Purchase price", "Current value",
		"Lent to / borrowed from", "Loan since", "Due", "Copy notes", "Item notes", "Never expose", "Added", "Item ID", "Copy ID"}}
	for _, it := range v.items("") {
		makers, others := people(it)
		cs := codes(it)
		var other []string
		for k, vals := range cs {
			switch k {
			case "isbn13", "isbn10", "ean", "upc", "catalogue_no":
				continue
			}
			for _, x := range vals {
				other = append(other, k+":"+x)
			}
		}
		sort.Strings(other)
		never := ""
		if b, _ := it["never_expose"].(bool); b {
			never = "yes"
		}
		for _, c := range liveCopies(it) {
			var who, since, due string
			if ln := v.openLoan[storage.Str(c, "id")]; ln != nil {
				who, since, due = v.friend[storage.Str(ln, "friend_id")], storage.Str(ln, "started_on"), storage.Str(ln, "due_on")
			}
			t.Rows = append(t.Rows, []any{storage.Str(it, "title"), storage.Str(it, "subtitle"), strings.Join(makers, ", "), strings.Join(others, ", "),
				mediaLabel(storage.Str(it, "media_type")), storage.Str(it, "publisher"), numCell(it, "published_year"), storage.Str(it, "language"),
				storage.Str(it, "edition"), storage.Str(it, "format_detail"), numCell(it, "pages"), numCell(it, "runtime"), storage.Str(it, "series_name"),
				storage.Str(it, "series_number"), strings.Join(cs["isbn13"], ", "), strings.Join(cs["isbn10"], ", "), strings.Join(append(cs["ean"], cs["upc"]...), ", "),
				strings.Join(cs["catalogue_no"], ", "), strings.Join(other, ", "), statusWords[storage.Str(c, "status")],
				strings.ReplaceAll(storage.Str(c, "former_reason"), "_", " "), storage.Str(c, "former_date"), v.location[storage.Str(c, "location_id")],
				storage.Str(c, "condition"), storage.Str(c, "purchase_date"), numCell(c, "purchase_price"), numCell(c, "current_value"),
				who, since, due, storage.Str(c, "notes"), storage.Str(it, "notes"), never, dateOf(storage.Str(c, "created_at")),
				storage.Str(it, "id"), storage.Str(c, "id")})
		}
	}
	return t
}

func mediaLabel(name string) string {
	if t, ok := mediatype.Get(name); ok {
		return t.Label
	}
	return name
}

func slashDate(d string) string { return strings.ReplaceAll(d, "-", "/") }

// goodreadsHeader is the header of Goodreads' own export, which both
// Goodreads and The StoryGraph import (StoryGraph's bulk import template
// has exactly these columns, checked 2026-12-16).
var goodreadsHeader = []string{"Book Id", "Title", "Author", "Author l-f", "Additional Authors", "ISBN", "ISBN13", "My Rating", "Average Rating",
	"Publisher", "Binding", "Number of Pages", "Year Published", "Original Publication Year", "Date Read", "Date Added", "Bookshelves",
	"Bookshelves with positions", "Exclusive Shelf", "My Review", "Spoiler", "Private Notes", "Read Count", "Owned Copies"}

// lastFirst turns "Bolesław Prus" into "Prus, Bolesław" (Goodreads'
// "Author l-f"); a single name stays as it is.
func lastFirst(name string) string {
	name = strings.TrimSpace(name)
	if strings.Contains(name, ",") {
		return name
	}
	if i := strings.LastIndex(name, " "); i > 0 {
		return name[i+1:] + ", " + name[:i]
	}
	return name
}

// goodreads writes books in Goodreads' export columns, with the owner's
// reading status, rating, date read and favourite (EXP-040). storyGraph
// fills the columns The StoryGraph requires (EXP-150): Author is never
// empty there.
func (v *view) goodreads(storyGraph bool) Table {
	t := Table{Header: goodreadsHeader}
	for _, it := range v.items(mediatype.Book) {
		makers, _ := people(it)
		author, more := "", ""
		if len(makers) > 0 {
			author, more = makers[0], strings.Join(makers[1:], ", ")
		}
		if author == "" && storyGraph {
			author = "Unknown"
		}
		cs := codes(it)
		m := v.myMarks(it)
		shelf, reads, read := "to-read", int64(0), ""
		switch storage.Str(m, "status") {
		case "read":
			shelf, reads, read = "read", 1, slashDate(storage.Str(m, "finished_on"))
		case "partly":
			shelf = "currently-reading"
		}
		shelves := ""
		if b, _ := m["favourite"].(bool); b {
			shelves = "favorites"
		}
		owned := int64(inLibrary(it))
		if storyGraph && owned > 1 { // StoryGraph: 1 = "I own a copy"
			owned = 1
		}
		t.Rows = append(t.Rows, []any{"", fullTitle(it), author, lastFirst(author), more, first(cs, "isbn10"), first(cs, "isbn13"), num(m, "rating"), "",
			storage.Str(it, "publisher"), storage.Str(it, "format_detail"), numCell(it, "pages"), numCell(it, "published_year"), "",
			read, slashDate(dateOf(storage.Str(it, "created_at"))), shelves, "", shelf, "", "",
			storage.Str(m, "note"), reads, owned})
	}
	return t
}

// myLibrary writes books in the columns of My Library's CSV export, which
// the importer reads too (IMP-010): English or Polish headers.
func (v *view) myLibrary(polish bool) Table {
	t := Table{Header: []string{"Title", "Authors", "Series", "Categories", "Published date", "Publisher", "Pages", "ISBN", "Read", "Read parts", "Comments", "Summary", "Cover path"}}
	yes, no := "Yes", "No"
	if polish {
		t.Header = []string{"Tytuł", "Autorzy", "Serie", "Kategorie", "Data publikacji", "Wydawca", "Stron", "ISBN", "Przeczytane", "Przeczytane fragmenty", "Komentarze", "Streszczenie", "Ścieżka okładki"}
		yes, no = "Tak", "Nie"
	}
	for _, it := range v.items(mediatype.Book) {
		makers, _ := people(it)
		cs := codes(it)
		read := no
		if storage.Str(v.myMarks(it), "status") == "read" {
			read = yes
		}
		series := storage.Str(it, "series_name")
		if n := storage.Str(it, "series_number"); series != "" && n != "" {
			series += " " + n
		}
		t.Rows = append(t.Rows, []any{fullTitle(it), strings.Join(makers, ", "), series, strings.Join(subjects(it), ", "), numCell(it, "published_year"),
			storage.Str(it, "publisher"), numCell(it, "pages"), first(cs, "isbn13", "isbn10"), read, "", storage.Str(it, "notes"), storage.Str(it, "description"), ""})
	}
	return t
}

var libibType = map[mediatype.Family]string{mediatype.Book: "book", mediatype.Film: "movie", mediatype.Music: "music", mediatype.Other: "book"}

// libib writes every item in Libib's CSV columns.
func (v *view) libib() Table {
	t := Table{Header: []string{"item_type", "title", "creators", "first_name", "last_name", "ean_isbn13", "upc_isbn10", "description", "publisher",
		"publish_date", "group", "tags", "notes", "price", "length", "number_of_discs", "number_of_players", "age_group", "ensemble", "aspect_ratio",
		"esrb", "rating", "review", "review_date", "status", "began", "completed", "added", "copies"}}
	for _, it := range v.items("") {
		makers, _ := people(it)
		fn, ln := "", ""
		if len(makers) > 0 {
			if i := strings.LastIndex(makers[0], " "); i > 0 {
				fn, ln = makers[0][:i], makers[0][i+1:]
			} else {
				ln = makers[0]
			}
		}
		cs := codes(it)
		m := v.myMarks(it)
		status := "Not begun"
		switch storage.Str(m, "status") {
		case "read":
			status = "Completed"
		case "partly":
			status = "In progress"
		}
		length := numCell(it, "pages")
		if mediatype.FamilyOf(storage.Str(it, "media_type")) != mediatype.Book {
			length = numCell(it, "runtime")
		}
		rating := any("")
		if r := num(m, "rating"); r > 0 {
			rating = r
		}
		t.Rows = append(t.Rows, []any{libibType[mediatype.FamilyOf(storage.Str(it, "media_type"))], fullTitle(it), strings.Join(makers, ", "), fn, ln,
			first(cs, "isbn13", "ean"), first(cs, "isbn10", "upc"), storage.Str(it, "description"), storage.Str(it, "publisher"),
			numCell(it, "published_year"), "", strings.Join(subjects(it), ", "), storage.Str(it, "notes"), "", length, "", "", "", "", "", "",
			rating, "", "", status, "", storage.Str(m, "finished_on"), dateOf(storage.Str(it, "created_at")), int64(inLibrary(it))})
	}
	return t
}

// WriteTableCSV writes any table as CSV in UTF-8 with a BOM, so Excel
// opens it right (reports, SRCH-100).
func WriteTableCSV(w io.Writer, t Table) error { return writeCSV(w, t, true) }

// WriteTableXLSX writes any table as a one-sheet Excel workbook (reports,
// SRCH-100). The sheet name is at most 31 characters.
func WriteTableXLSX(w io.Writer, sheet string, t Table) error { return writeXLSX(w, sheet, t) }
