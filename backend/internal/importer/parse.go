// Package importer reads other catalogues' exports into the library (IMP):
// format detection and column mapping, clean-up of identifiers and text, a
// dry run, one batch with undo, and background enrichment within the
// sources' limits.
package importer

import (
	"bytes"
	"encoding/csv"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Fields a column can be mapped to. Item fields first, then the owner's
// marks, then one copy's details (IMP-010).
var Fields = []string{"title", "subtitle", "authors", "other_people", "media_type", "series", "series_number", "subjects", "year", "publisher",
	"pages", "runtime", "length", "format", "isbn", "catalogue_no", "item_id", "notes", "description", "language", "edition", "never_expose",
	"read", "shelf", "date_read", "rating",
	"copies", "status", "left_reason", "left_on", "location", "condition", "purchase_date", "purchase_price", "current_value", "copy_notes",
	"loan_friend", "loan_since", "loan_due", "ignore"}

// Table is a parsed file.
type Table struct {
	Header []string
	Rows   [][]string
}

// MaxFileBytes is the upload limit (IMP-020).
const MaxFileBytes = 50 << 20

// MaxCells limits the cells of an import file, empty ones included (NFR-060):
// a file of a few kilobytes can otherwise unpack to gigabytes in memory.
// 2 million cells are about 55,000 copies in our own spreadsheet.
const MaxCells = 2_000_000

var errTooManyCells = platform.Invalid("too_many_cells", "The file is too large: it has more than 2 million cells. Split it into smaller files.")

// ParseCSV reads CSV or TSV (comma, semicolon or tab, detected from the
// header), with or without a BOM, in UTF-8 or Windows-1250.
func ParseCSV(b []byte) (*Table, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(b) {
		b = []byte(decode1250(b))
	}
	first := b
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		first = b[:i]
	}
	sep := ','
	best := bytes.Count(first, []byte{','})
	for _, c := range []rune{';', '\t'} {
		if n := bytes.Count(first, []byte(string(c))); n > best {
			sep, best = c, n
		}
	}
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var all [][]string
	for cells := 0; ; {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, platform.Invalid("bad_csv", "The file could not be read as CSV: "+err.Error())
		}
		if cells += len(row); cells > MaxCells {
			return nil, errTooManyCells
		}
		all = append(all, row)
	}
	if len(all) == 0 {
		return nil, platform.Invalid("empty", "The file is empty.")
	}
	t := &Table{Header: all[0]}
	for i := range t.Header {
		t.Header[i] = strings.TrimSpace(t.Header[i])
	}
	for _, row := range all[1:] {
		empty := true
		for _, c := range row {
			if strings.TrimSpace(c) != "" {
				empty = false
				break
			}
		}
		if !empty {
			t.Rows = append(t.Rows, row)
		}
	}
	if len(t.Rows) == 0 {
		return nil, platform.Invalid("empty", "The file has a header but no rows.")
	}
	if format, _ := DetectMapping(t, ""); format == "synlibris" {
		for _, row := range t.Rows { // EXP-040: guarded against spreadsheet formulas
			for i := range row {
				row[i] = platform.SheetTextBack(row[i])
			}
		}
	}
	return t, nil
}

// headerFields maps folded column names of known exports to fields: My
// Library (Polish and English headers) and plain spreadsheets.
var headerFields = map[string]string{
	"tytul": "title", "title": "title",
	"podtytul": "subtitle", "subtitle": "subtitle",
	"autorzy": "authors", "autor": "authors", "authors": "authors", "author": "authors", "author l-f": "ignore", "additional authors": "authors",
	"serie": "series", "seria": "series", "series": "series",
	"kategorie": "subjects", "categories": "subjects", "tags": "subjects", "subjects": "subjects", "bookshelves": "ignore",
	"data publikacji": "year", "publication date": "year", "published date": "year", "date published": "year", "year": "year", "year published": "year",
	"wydawca": "publisher", "wydawnictwo": "publisher", "publisher": "publisher",
	"stron": "pages", "strony": "pages", "liczba stron": "pages", "pages": "pages", "number of pages": "pages", "page count": "pages",
	"isbn": "isbn", "isbn13": "isbn", "isbn-13": "isbn", "isbn-10": "isbn", "ean": "isbn", "ean/isbn": "isbn", "ean / isbn": "isbn",
	"przeczytane": "read", "read": "read", "exclusive shelf": "shelf",
	"komentarze": "notes", "comments": "notes", "notes": "notes", "my review": "notes", "private notes": "notes",
	"streszczenie": "description", "summary": "description", "description": "description",
	"jezyk": "language", "language": "language",
	"wydanie": "edition", "edition": "edition",
	"media type": "media_type", "binding": "format", "format": "format",
	"my rating": "rating", "rating": "rating", "date read": "date_read",
	"location": "location", "condition": "condition", "purchase date": "purchase_date", "purchase price": "purchase_price",
	"current value": "current_value", "copies": "copies",
}

// formatFields are the columns of one format's own export, over the
// general names above.
var formatFields = map[string]map[string]string{
	// SynLibris' spreadsheet: one row per copy (EXP-040)
	"synlibris": {
		"authors / artists / directors": "authors", "other people": "other_people", "publisher / label": "publisher", "runtime (min)": "runtime",
		"no. in series": "series_number", "ean / upc": "isbn", "catalogue number": "catalogue_no", "other codes": "ignore",
		"status": "status", "left the library": "left_reason", "left on": "left_on", "lent to / borrowed from": "loan_friend",
		"loan since": "loan_since", "due": "loan_due", "copy notes": "copy_notes", "item notes": "notes", "never expose": "never_expose",
		"added": "ignore", "item id": "item_id", "copy id": "ignore",
	},
	"libib": {
		"item_type": "media_type", "creators": "authors", "first_name": "ignore", "last_name": "ignore", "ean_isbn13": "isbn",
		"upc_isbn10": "isbn", "publish_date": "year", "group": "ignore", "tags": "subjects", "price": "purchase_price", "length": "length",
		"number_of_discs": "ignore", "number_of_players": "ignore", "age_group": "ignore", "ensemble": "ignore", "aspect_ratio": "ignore",
		"esrb": "ignore", "review": "ignore", "review_date": "ignore", "status": "read", "began": "ignore", "completed": "date_read",
		"added": "ignore", "copies": "copies",
	},
	"goodreads": {
		"book id": "ignore", "average rating": "ignore", "original publication year": "ignore", "date added": "ignore",
		"shelves": "shelf", "bookshelves with positions": "ignore", "spoiler": "ignore", "read count": "ignore", "owned copies": "ignore",
	},
	// The StoryGraph's own export (not the Goodreads template it imports)
	"storygraph": {
		"contributors": "ignore", "isbn/uid": "isbn", "read status": "shelf", "date added": "ignore", "last date read": "date_read",
		"dates read": "ignore", "read count": "ignore", "star rating": "rating", "review": "notes", "owned?": "ignore",
	},
}

func init() {
	// Lubimyczytać files come from community exporters in Goodreads' columns
	formatFields["lubimyczytac"] = formatFields["goodreads"]
}

// polishShelves are Lubimyczytać's own shelves (IMP-010).
var polishShelves = map[string]bool{"przeczytane": true, "chce przeczytac": true, "teraz czytam": true, "czytam teraz": true}

// DetectMapping names the format and pre-maps known columns (IMP-010).
// The file name and the shelves column tell a Lubimyczytać file from a
// Goodreads one: they share Goodreads' columns.
func DetectMapping(t *Table, fileName string) (format string, mapping map[string]string) {
	header := t.Header
	has := map[string]bool{}
	for _, h := range header {
		has[platform.Fold(h)] = true
	}
	switch {
	case has["item id"] && has["copy id"] && (has["media type"] || has["authors / artists / directors"]):
		format = "synlibris"
	case has["item_type"] && (has["ean_isbn13"] || has["creators"]):
		format = "libib"
	case has["read status"] && (has["star rating"] || has["isbn/uid"]):
		format = "storygraph"
	case has["tytul"] && has["autorzy"] && (has["sciezka okladki"] || has["przeczytane"]):
		format = "mylibrary"
	case has["title"] && has["authors"] && (has["cover path"] || has["read"]):
		format = "mylibrary"
	case has["exclusive shelf"] || has["bookshelves"] || has["shelves"] && has["my rating"]:
		format = "goodreads"
		if strings.Contains(platform.Fold(fileName), "lubimyczytac") || polishShelfIn(t) {
			format = "lubimyczytac"
		}
	default:
		format = "csv"
	}
	mapping = map[string]string{}
	over := formatFields[format]
	for _, h := range header {
		f := platform.Fold(h)
		if v, ok := over[f]; ok {
			mapping[h] = v
		} else if v, ok := headerFields[f]; ok {
			mapping[h] = v
		} else {
			mapping[h] = "ignore"
		}
	}
	// ISBN columns: prefer ISBN13 over ISBN when both exist
	if has["isbn13"] {
		for _, h := range header {
			if platform.Fold(h) == "isbn" {
				mapping[h] = "ignore"
			}
		}
	}
	return format, mapping
}

// polishShelfIn: a shelves column holds one of Lubimyczytać's shelf names.
func polishShelfIn(t *Table) bool {
	for i, h := range t.Header {
		if f := platform.Fold(h); f != "shelves" && f != "exclusive shelf" && f != "bookshelves" {
			continue
		}
		for _, r := range t.Rows {
			if i >= len(r) {
				continue
			}
			for _, s := range strings.Split(r[i], ",") {
				if polishShelves[platform.Fold(strings.TrimSpace(s))] {
					return true
				}
			}
		}
	}
	return false
}

// ValidateMapping checks a mapping sent by the owner.
func ValidateMapping(header []string, m map[string]string) error {
	ok := map[string]bool{}
	for _, f := range Fields {
		ok[f] = true
	}
	title := false
	for _, h := range header {
		f := m[h]
		if f == "" {
			continue
		}
		if !ok[f] {
			return platform.Invalid("bad_mapping", "Unknown field "+f+".")
		}
		if f == "title" {
			title = true
		}
	}
	if !title {
		return platform.Invalid("no_title", "Map one column to Title.")
	}
	return nil
}
