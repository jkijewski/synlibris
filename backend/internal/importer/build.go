package importer

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Row is one row as it will be imported.
type Row struct {
	N            int                   `json:"row"` // 1 = first data row
	Title        string                `json:"title"`
	Subtitle     string                `json:"subtitle,omitempty"`
	Authors      []string              `json:"authors,omitempty"`
	Others       []catalog.Contributor `json:"other_people,omitempty"` // "Jan Kowalski (illustrator)"
	Series       string                `json:"series,omitempty"`
	SeriesNumber string                `json:"series_number,omitempty"`
	Subjects     []string              `json:"subjects,omitempty"`
	Year         int                   `json:"year,omitempty"`
	Publisher    string                `json:"publisher,omitempty"`
	Pages        int                   `json:"pages,omitempty"`
	ISBN         string                `json:"isbn,omitempty"`     // normalised ISBN-13 or other code
	ISBNRaw      string                `json:"isbn_raw,omitempty"` // as in the file
	Read         bool                  `json:"read,omitempty"`
	Notes        string                `json:"notes,omitempty"`
	Description  string                `json:"description,omitempty"`
	Language     string                `json:"language,omitempty"`
	Edition      string                `json:"edition,omitempty"`
	OtherKind    string                `json:"other_kind,omitempty"` // oclc, lccn, asin: kept with its type
	OtherID      string                `json:"other_id,omitempty"`
	Problem      string                `json:"problem,omitempty"`    // mistyped, not_a_book, unreadable, no_title
	Suggestion   string                `json:"suggestion,omitempty"` // ISBN correction for the owner to accept
	MediaType    string                `json:"media_type,omitempty"` // book when the file does not say
	Format       string                `json:"format,omitempty"`
	Runtime      int                   `json:"runtime,omitempty"`
	CatalogueNo  string                `json:"catalogue_no,omitempty"`
	NeverExpose  bool                  `json:"never_expose,omitempty"`
	ReadState    string                `json:"read_state,omitempty"` // read, partly: the importing owner's mark
	DateRead     string                `json:"date_read,omitempty"`
	Rating       int                   `json:"rating,omitempty"` // 1–5 hearts
	Skip         string                `json:"skip,omitempty"`   // to_read (not owned), game (Libib): not imported
	Copy         CopyRow               `json:"copy"`

	fileItem string // the file's own item id (SynLibris files): rows with one id are copies of one item
	code     *lookup.Code
}

// CopyRow is one copy's details from the file (SynLibris' spreadsheet,
// Libib's copies and price).
type CopyRow struct {
	Count         int      `json:"count,omitempty"`  // Libib: this many copies
	Status        string   `json:"status,omitempty"` // in_library (default), lent_out, borrowed, former
	LeftReason    string   `json:"left_reason,omitempty"`
	LeftOn        string   `json:"left_on,omitempty"`
	Location      string   `json:"location,omitempty"`
	Condition     string   `json:"condition,omitempty"`
	PurchaseDate  string   `json:"purchase_date,omitempty"`
	PurchasePrice *float64 `json:"purchase_price,omitempty"`
	CurrentValue  *float64 `json:"current_value,omitempty"`
	Notes         string   `json:"notes,omitempty"`
	Friend        string   `json:"friend,omitempty"` // lent to / borrowed from
	LoanSince     string   `json:"loan_since,omitempty"`
	LoanDue       string   `json:"loan_due,omitempty"`
}

var reOtherID = regexp.MustCompile(`(?i)^\s*(oclc|lccn|asin)\s*[:#]?\s*(\S+)\s*$`)

// dropAuthorTail removes a shop-style " - A. Author Name" from a title when
// the name is one of the authors.
func dropAuthorTail(title string, authors []string) string {
	i := strings.LastIndex(title, " - ")
	if i <= 0 || len(authors) == 0 {
		return title
	}
	tailWords := strings.Fields(title[i+3:])
	if len(tailWords) > 5 {
		return title
	}
	for _, a := range authors {
		f := strings.Fields(platform.Fold(a))
		if len(f) == 0 {
			continue
		}
		sur := f[len(f)-1]
		for _, w := range tailWords {
			fw := platform.Fold(w)
			// a broken letter in the tail still counts ("SieĹski" ~ "Sienski")
			if fw == sur || (mojibakeScore(w) > 0 && len(sur) >= 4 && strings.HasPrefix(fw, sur[:3])) {
				return strings.TrimSpace(title[:i])
			}
		}
	}
	return title
}

// "Title (Series, #10)" as Goodreads and shops write it
var reSeriesInTitle = regexp.MustCompile(`\s*\(([^()]+?),?\s*#(\d+)\)\s*$`)

var reSeriesNo = regexp.MustCompile(`^(.*?)[\s,]*(?:[#(]|\bt\.|\btom\b|\bvol\.?|\bnr\.?)\s*(\d+[a-z]?)\)?\s*$`)

// Build turns a table into rows with the clean-up applied (IMP-050, IMP-060).
// format is the detected format: Libib's games are skipped.
func Build(t *Table, mapping map[string]string, format string) []Row {
	col := map[string][]int{}
	for i, h := range t.Header {
		if f := mapping[h]; f != "" && f != "ignore" {
			col[f] = append(col[f], i)
		}
	}
	vocab := Vocab{}
	for _, rec := range t.Rows {
		for _, c := range rec {
			vocab.AddText(FixMojibake(c))
		}
	}
	get := func(rec []string, f string) string {
		var parts []string
		for _, i := range col[f] {
			if i < len(rec) {
				if v := strings.TrimSpace(vocab.Repair(FixMojibake(rec[i]))); v != "" {
					parts = append(parts, v)
				}
			}
		}
		return strings.Join(parts, ", ")
	}
	// Lubimyczytać rates from 1 to 10 (its exporters keep that scale unless
	// asked for Goodreads' 1–5, which also turns the shelves English)
	tenPoint := format == "lubimyczytac" && polishShelfIn(t)
	for _, rec := range t.Rows {
		if r, err := strconv.ParseFloat(strings.ReplaceAll(get(rec, "rating"), ",", "."), 64); err == nil && r > 5 {
			tenPoint = true
		}
	}
	var rows []Row
	for n, rec := range t.Rows {
		r := Row{N: n + 1}
		r.Title, r.Subtitle = CleanTitle(get(rec, "title"))
		if st := get(rec, "subtitle"); st != "" {
			r.Subtitle, _ = CleanTitle(st)
		} else if i := strings.Index(r.Title, ": "); i > 0 && r.Subtitle == "" && len(col["subtitle"]) == 0 {
			// one title column: "Lalka: powieść" as Goodreads and our own exports write it
			r.Title, r.Subtitle = strings.TrimSpace(r.Title[:i]), strings.TrimSpace(r.Title[i+2:])
		}
		r.Authors = People(get(rec, "authors"))
		r.Others = others(get(rec, "other_people"))
		r.Title = dropAuthorTail(r.Title, r.Authors)
		r.Series = strings.TrimSpace(get(rec, "series"))
		r.SeriesNumber = strings.TrimSpace(get(rec, "series_number"))
		if m := reSeriesInTitle.FindStringSubmatch(r.Title); m != nil {
			r.Title = strings.TrimSpace(r.Title[:len(r.Title)-len(m[0])])
			if r.Series == "" {
				r.Series, r.SeriesNumber = strings.TrimSpace(m[1]), m[2]
			}
		}
		if m := reSeriesNo.FindStringSubmatch(r.Series); m != nil && r.SeriesNumber == "" && strings.TrimSpace(m[1]) != "" {
			r.Series, r.SeriesNumber = strings.TrimSpace(m[1]), m[2]
		}
		mt := get(rec, "media_type")
		r.MediaType = mediaTypeOf(mt)
		if format == "libib" && platform.Fold(mt) == "game" {
			r.Skip = "game"
		}
		if r.MediaType == "" {
			r.MediaType = "book"
		}
		book := mediatype.FamilyOf(r.MediaType) == mediatype.Book
		r.Subjects = List(get(rec, "subjects"))
		r.Year = Year(get(rec, "year"))
		r.Publisher = CleanPublisher(get(rec, "publisher"))
		r.Pages = Pages(get(rec, "pages"))
		r.Runtime = minutes(get(rec, "runtime"))
		if l := get(rec, "length"); l != "" {
			if book {
				r.Pages = Pages(l)
			} else {
				r.Runtime = minutes(l)
			}
		}
		r.Format = get(rec, "format")
		r.CatalogueNo = get(rec, "catalogue_no")
		r.fileItem = get(rec, "item_id")
		r.NeverExpose = Truthy(get(rec, "never_expose"))
		r.ReadState = readState(get(rec, "read"))
		if st, toRead := shelfState(get(rec, "shelf")); toRead {
			r.Skip = "to_read"
		} else if st != "" && r.ReadState != "read" {
			r.ReadState = st
		}
		r.Read = r.ReadState == "read"
		r.DateRead = dateOf(get(rec, "date_read"))
		r.Rating = rating(get(rec, "rating"), tenPoint)
		r.Notes = get(rec, "notes")
		r.Description = get(rec, "description")
		r.Language = get(rec, "language")
		r.Edition = get(rec, "edition")
		r.Copy = CopyRow{Status: copyStatus(get(rec, "status")), LeftReason: leftReason(get(rec, "left_reason")), LeftOn: dateOf(get(rec, "left_on")),
			Location: get(rec, "location"), Condition: condition(get(rec, "condition")), PurchaseDate: dateOf(get(rec, "purchase_date")),
			PurchasePrice: money(get(rec, "purchase_price")), CurrentValue: money(get(rec, "current_value")), Notes: get(rec, "copy_notes"),
			Friend: get(rec, "loan_friend"), LoanSince: fullDate(get(rec, "loan_since")), LoanDue: fullDate(get(rec, "loan_due"))}
		if len(col["copies"]) > 0 {
			r.Copy.Count = copiesCount(get(rec, "copies"))
		}
		r.ISBNRaw = strings.Trim(get(rec, "isbn"), `="' `) // Goodreads writes ="0441172717"
		if m := reOtherID.FindStringSubmatch(r.ISBNRaw); m != nil {
			r.OtherKind, r.OtherID, r.ISBNRaw = strings.ToLower(m[1]), m[2], ""
		}
		if format == "storygraph" && len(digitsX(r.ISBNRaw)) < 10 {
			r.ISBNRaw = "" // StoryGraph's own id of a book without an ISBN
		}
		if r.ISBNRaw != "" {
			// several numbers in one cell: the first valid one wins
			var cc CodeCheck
			for _, part := range strings.FieldsFunc(r.ISBNRaw, func(c rune) bool { return c == ',' || c == ';' }) {
				cc = CheckCode(part)
				if cc.Code != nil {
					break
				}
			}
			r.Problem, r.Suggestion, r.code = cc.Problem, cc.Suggestion, cc.Code
			if cc.Problem == "not_a_book" && !book {
				r.Problem = "" // a CD's or film's barcode
			}
			if cc.Code != nil {
				r.ISBN = firstNonEmpty(cc.Code.ISBN13, cc.Code.EAN13, cc.Code.ISSN, cc.Code.UPC12)
			}
		}
		if r.Title == "" {
			r.Problem = "no_title"
		}
		rows = append(rows, r)
	}
	return rows
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func (r Row) key() string {
	if r.fileItem != "" {
		return "id:" + r.fileItem
	}
	if r.ISBN != "" {
		return r.ISBN
	}
	a := ""
	if len(r.Authors) > 0 {
		a = platform.Fold(r.Authors[0])
	}
	return "t:" + platform.Fold(r.Title) + "|" + platform.Fold(r.Subtitle) + "|" + a
}

// count is how many copies one row stands for (Libib's copies column).
func (c CopyRow) count() int {
	return max(1, c.Count)
}

// input is a new copy as the catalogue takes it: at home or borrowed; a
// lent-out or former copy starts at home and changes after (copyState).
func (c CopyRow) input() *catalog.CopyInput {
	in := &catalog.CopyInput{}
	if c.Status == catalog.StatusBorrowed {
		st := catalog.StatusBorrowed
		in.Status = &st
	}
	str := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	in.Location, in.Condition, in.PurchaseDate, in.Notes = str(c.Location), str(c.Condition), str(c.PurchaseDate), str(c.Notes)
	in.PurchasePrice, in.CurrentValue = c.PurchasePrice, c.CurrentValue
	return in
}

// makerRole is the role of a media type's main people: authors of books,
// artists of music, directors of films.
func makerRole(mediaType string) string {
	switch mediatype.FamilyOf(mediaType) {
	case mediatype.Music:
		return "artist"
	case mediatype.Film:
		return "director"
	}
	return "author"
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func itemInput(r Row) catalog.ItemInput {
	mt := r.MediaType
	if mt == "" {
		mt = "book"
	}
	in := catalog.ItemInput{MediaType: mt, Title: r.Title, Subtitle: r.Subtitle, Publisher: r.Publisher, PublishedYear: r.Year,
		Pages: r.Pages, Runtime: r.Runtime, FormatDetail: r.Format, SeriesName: r.Series, SeriesNumber: r.SeriesNumber, Notes: r.Notes,
		Description: r.Description, Language: r.Language, Edition: r.Edition, NeverExpose: r.NeverExpose}
	role := makerRole(mt)
	for _, p := range r.Authors {
		in.Contributors = append(in.Contributors, catalog.Contributor{Name: p, Role: role})
	}
	in.Contributors = append(in.Contributors, r.Others...)
	if c := r.code; c != nil {
		switch {
		case c.ISBN13 != "":
			in.Identifiers = append(in.Identifiers, catalog.Identifier{Kind: "isbn13", Value: c.ISBN13})
			if c.ISBN10 != "" {
				in.Identifiers = append(in.Identifiers, catalog.Identifier{Kind: "isbn10", Value: c.ISBN10})
			}
		case c.ISSN != "":
			in.Identifiers = append(in.Identifiers, catalog.Identifier{Kind: "issn", Value: c.ISSN})
		case c.EAN13 != "":
			in.Identifiers = append(in.Identifiers, catalog.Identifier{Kind: "ean", Value: c.EAN13})
		case c.UPC12 != "":
			in.Identifiers = append(in.Identifiers, catalog.Identifier{Kind: "upc", Value: c.UPC12})
		}
	}
	if r.OtherID != "" {
		in.Identifiers = append(in.Identifiers, catalog.Identifier{Kind: r.OtherKind, Value: r.OtherID})
	}
	for _, no := range strings.Split(r.CatalogueNo, ",") {
		if no = strings.TrimSpace(no); no != "" {
			in.Identifiers = append(in.Identifiers, catalog.Identifier{Kind: "catalogue_no", Value: no})
		}
	}
	ex := map[string]any{}
	if len(r.Subjects) > 0 {
		ex["subjects"] = r.Subjects
	}
	if r.Problem != "" {
		ex["import_problem"] = r.Problem
		if m := reOtherID.FindStringSubmatch(r.ISBNRaw); m != nil {
			r.OtherKind, r.OtherID, r.ISBNRaw = strings.ToLower(m[1]), m[2], ""
		}
		if r.ISBNRaw != "" {
			ex["import_isbn"] = r.ISBNRaw
		}
	}
	if len(ex) > 0 {
		in.Extra, _ = json.Marshal(ex)
	}
	in.FieldSources = []catalog.FieldSource{{Field: "title", Provider: "import"}}
	return in
}
