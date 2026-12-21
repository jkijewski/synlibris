package importer

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Bad-ISBN repair (IMP-080): try to fix a bad ISBN by checking the
// title and author against the catalogues; when that does not help, report it.
//
// An imported ISBN is bad when it is not a valid ISBN (mistyped, unreadable),
// when no catalogue knows it, or when the catalogues say it is another book
// (other title and other author). The repair asks the catalogues for the
// imported title and author and looks for an edition that matches both:
//   - an invalid ISBN is replaced by the edition found: the item had no ISBN,
//     so this only fills a missing field (IMP-080);
//   - a valid ISBN is never overwritten without the owner's decision: the
//     edition found is only proposed in the report.
// Anything not repaired is listed in the import's bad-ISBN report.

// Repair is the outcome for one imported item, shown in the report.
type Repair struct {
	Outcome        string      `json:"outcome"`                   // repaired, proposed, unresolved
	Problem        string      `json:"problem"`                   // mistyped, unreadable, missing (none in the file), unknown (no catalogue has it), other_book
	Imported       string      `json:"imported,omitempty"`        // the ISBN as imported
	ISBN           string      `json:"isbn,omitempty"`            // the edition found (repaired or proposed)
	Source         string      `json:"source,omitempty"`          // catalogue that confirmed it
	How            string      `json:"how,omitempty"`             // typo_fix, close_isbn, year_publisher, only_edition, accepted
	CatalogueTitle string      `json:"catalogue_title,omitempty"` // other_book: what the imported ISBN is
	Candidates     []Candidate `json:"candidates,omitempty"`      // unresolved: editions with the same title and author
}

// Candidate is an edition shown in the report when no single one fits.
type Candidate struct {
	ISBN      string `json:"isbn"`
	Title     string `json:"title"`
	Authors   string `json:"authors,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Year      int    `json:"year,omitempty"`
	Source    string `json:"source"`
}

// ReportCandidates is the most editions listed for an unresolved row.
const ReportCandidates = 5

// errPostpone: a source was out of budget or paused; try again on Resume.
type postpone struct{}

func (postpone) Error() string { return "sources not available now" }

// repair looks for the right edition of item it; raw is the ISBN as
// imported, problem why it is bad. A nil Repair with postpone means the
// sources could not be asked now.
func (s *Service) repair(ctx context.Context, it *catalog.Item, raw, problem string) (*Repair, error) {
	r := &Repair{Outcome: "unresolved", Problem: problem, Imported: raw}
	authors := authorsOf(it)
	// 1. a typo the preview could fix (wrong prefix, one extra digit): confirmed
	// when the catalogue's record has the imported title and author
	if problem == "mistyped" {
		if sug := CheckCode(raw).Suggestion; sug != "" {
			res, err := s.Lookup.Lookup(ctx, sug)
			if err != nil {
				return nil, err
			}
			if c := res.Candidate; c != nil && sameBook(it.Title, authors, c.Record) {
				r.Outcome, r.ISBN, r.Source, r.How = "repaired", sug, sourceOf(c), "typo_fix"
				return r, nil
			}
			if c := res.Candidate; c == nil && unavailable(res.Attempts) {
				return nil, postpone{}
			}
		}
	}
	// 2. the catalogues' editions with the imported title and author
	q := lookup.SearchQuery{Title: it.Title}
	if len(authors) > 0 {
		q.Author = authors[0]
	}
	if strings.TrimSpace(q.Title) == "" {
		return r, nil
	}
	recs, attempts, err := s.Lookup.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	var eds []edition
	seen := map[string]bool{}
	for _, rec := range recs {
		isbn := isbnOf(rec)
		if isbn == "" || seen[isbn] || !sameBook(it.Title, authors, rec) {
			continue
		}
		seen[isbn] = true
		eds = append(eds, edition{rec: rec, isbn: isbn, dist: isbnDistance(raw, isbn)})
	}
	if len(eds) == 0 && unavailable(attempts) {
		return nil, postpone{}
	}
	if e, how := pick(eds, it); e != nil {
		r.ISBN, r.Source, r.How = e.isbn, e.rec.Source, how
		// applied without asking only when the item has no ISBN and the choice
		// is safe: a typo away from the imported digits, or nothing readable
		// was imported; a far-off edition (another volume?) is only proposed
		r.Outcome = "proposed"
		if (problem == "mistyped" || problem == "unreadable" || problem == "missing") && (how == "close_isbn" || len(digitsX(raw)) < 10) {
			r.Outcome = "repaired"
		}
		if r.ISBN == normISBN(raw) {
			r.Outcome = "unresolved" // the catalogue agrees with the import after all
		}
		return r, nil
	}
	sort.SliceStable(eds, func(i, j int) bool { return eds[i].dist < eds[j].dist })
	for i, e := range eds {
		if i == ReportCandidates {
			break
		}
		r.Candidates = append(r.Candidates, Candidate{ISBN: e.isbn, Title: fullTitle(e.rec), Authors: peopleOf(e.rec),
			Publisher: e.rec.Publisher, Year: e.rec.Year, Source: e.rec.Source})
	}
	return r, nil
}

type edition struct {
	rec  lookup.Record
	isbn string
	dist int
}

// pick chooses one edition only when the choice is clear: the one ISBN that
// differs from the imported one by a typo or two; else the one whose year
// and publisher fit the import; else the only edition there is.
func pick(eds []edition, it *catalog.Item) (*edition, string) {
	var close []int
	for i, e := range eds {
		if e.dist <= 2 {
			close = append(close, i)
		}
	}
	if len(close) == 1 {
		return &eds[close[0]], "close_isbn"
	}
	if it.PublishedYear > 0 || it.Publisher != "" {
		var fit []int
		for i, e := range eds {
			if (it.PublishedYear == 0 || e.rec.Year == it.PublishedYear) && samePublisher(it.Publisher, e.rec.Publisher) {
				fit = append(fit, i)
			}
		}
		if len(fit) == 1 {
			return &eds[fit[0]], "year_publisher"
		}
		if len(fit) == 0 {
			return nil, ""
		}
	}
	if len(eds) == 1 {
		return &eds[0], "only_edition"
	}
	return nil, ""
}

// otherBook: the catalogue's record for the imported ISBN is clearly another
// book: neither the title nor any author fits.
// OtherBook reports that a catalogue record found by an item's code is
// plainly another work: neither title nor author fit and no title word is
// shared (IMP-080; also used by "Check catalogues again", LKP-180).
func OtherBook(it *catalog.Item, c lookup.Record) bool { return otherBook(it, c) }

func otherBook(it *catalog.Item, c lookup.Record) bool {
	if c.Title == "" || it.Title == "" {
		return false
	}
	if titleFits(it.Title, c) {
		return false
	}
	authors := authorsOf(it)
	if len(authors) > 0 && len(c.People) > 0 && authorFits(authors, c.People) {
		return false
	}
	return wordOverlap(it.Title, c.Title+" "+c.Subtitle+" "+c.OriginalTitle) == 0
}

// sameBook: title and author fit (formatting, subtitle and accents aside).
func sameBook(title string, authors []string, rec lookup.Record) bool {
	if !titleFits(title, rec) {
		return false
	}
	return len(authors) == 0 || len(rec.People) == 0 || authorFits(authors, rec.People)
}

func titleFits(title string, rec lookup.Record) bool {
	a := key(title)
	if a == "" {
		return false
	}
	for _, t := range []string{rec.Title, rec.Title + " " + rec.Subtitle, rec.OriginalTitle} {
		b := key(t)
		if b == "" {
			continue
		}
		// "Title: subtitle" against "Title", either way round
		if a == b || strings.HasPrefix(a, b+" ") || strings.HasPrefix(b, a+" ") {
			return true
		}
	}
	return false
}

// authorFits: a surname of an imported author is a word of a catalogue name.
func authorFits(authors []string, people []lookup.Person) bool {
	for _, a := range authors {
		sn := surnameOf(a)
		if sn == "" {
			continue
		}
		for _, p := range people {
			if slices.Contains(strings.Fields(key(p.Name)), sn) {
				return true
			}
		}
	}
	return false
}

// surnameOf: "Lem, Stanisław" and "Stanisław Lem" both give "lem".
func surnameOf(name string) string {
	if i := strings.Index(name, ","); i > 0 {
		name = name[:i]
	}
	f := strings.Fields(key(name))
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

// key folds accents and case and keeps letters and digits only.
func key(s string) string {
	s = platform.Fold(s)
	var b strings.Builder
	space := true
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func wordOverlap(a, b string) int {
	in := map[string]bool{}
	for w := range strings.FieldsSeq(key(b)) {
		if len([]rune(w)) >= 3 {
			in[w] = true
		}
	}
	n := 0
	for w := range strings.FieldsSeq(key(a)) {
		if in[w] {
			n++
			in[w] = false
		}
	}
	return n
}

func samePublisher(imp, cat string) bool {
	a, b := key(imp), key(cat)
	if a == "" {
		return true
	}
	if b == "" {
		return false
	}
	return strings.Contains(a, b) || strings.Contains(b, a) || wordOverlap(imp, cat) > 0
}

func authorsOf(it *catalog.Item) []string {
	var out []string
	for _, c := range it.Contributors {
		if c.Role == "" || c.Role == "author" {
			out = append(out, c.Name)
		}
	}
	return out
}

func isbnOf(rec lookup.Record) string {
	if v := rec.Identifiers["isbn13"]; v != "" {
		return normISBN(v)
	}
	if v := rec.Identifiers["isbn10"]; v != "" {
		return normISBN(v)
	}
	return ""
}

func normISBN(raw string) string {
	c, ok := lookup.Normalize(raw)
	if !ok || c.ISBN13 == "" {
		return ""
	}
	return c.ISBN13
}

// isbnDistance is the edit distance between the imported digits and an
// ISBN, in its 13- or 10-digit form, whichever is closer.
func isbnDistance(raw, isbn13 string) int {
	d := strings.ToUpper(digitsX(raw))
	if len(d) < 5 {
		return 99
	}
	best := levenshtein(d, isbn13)
	if c, ok := lookup.Normalize(isbn13); ok && c.ISBN10 != "" {
		if x := levenshtein(d, c.ISBN10); x < best {
			best = x
		}
	}
	return best
}

func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// unavailable: no source could be asked (all out of budget, paused or
// failing); one flaky source among several that answered does not count.
func unavailable(attempts []lookup.Attempt) bool {
	down := 0
	for _, at := range attempts {
		switch at.Result {
		case "found", "not_found":
			return false
		case "skipped_budget", "paused", "error", "timeout", "offline":
			down++
		}
	}
	return down > 0
}

func sourceOf(c *lookup.Merged) string {
	if c.Source != "" {
		return c.Source
	}
	return c.FieldSources["title"]
}

func fullTitle(r lookup.Record) string {
	if r.Subtitle != "" {
		return r.Title + ": " + r.Subtitle
	}
	return r.Title
}

func peopleOf(r lookup.Record) string {
	var ns []string
	for _, p := range r.People {
		if p.Role == "" || p.Role == "author" {
			ns = append(ns, p.Name)
		}
	}
	return strings.Join(ns, "; ")
}

// saveRepair stores the outcome on the import row for the report.
func (s *Service) saveRepair(ctx context.Context, batch, item string, r *Repair) error {
	var v any
	if r != nil {
		b, _ := json.Marshal(r)
		v = string(b)
	}
	_, err := s.DB.W.ExecContext(ctx, `UPDATE import_item SET repair=? WHERE batch_id=? AND item_id=? AND created=1`, v, batch, item)
	return err
}

// Accept is the owner's decision on a report row: the proposed edition, or
// one of the editions listed, becomes the item's ISBN (replacing a wrong
// valid one), and the item's missing data is then filled from it (IMP-080).
func (s *Service) Accept(ctx context.Context, a identity.Actor, batchID, itemID, isbn string) (*ReportRow, error) {
	if _, err := s.Get(ctx, a, batchID); err != nil {
		return nil, err
	}
	var js string
	if err := s.DB.R.QueryRowContext(ctx, `SELECT COALESCE(repair,'') FROM import_item WHERE batch_id=? AND item_id=? AND created=1`, batchID, itemID).Scan(&js); err != nil || js == "" {
		return nil, platform.NotFound("No such report row.")
	}
	var r Repair
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		return nil, err
	}
	if isbn == "" {
		isbn = r.ISBN
	}
	want := normISBN(isbn)
	ok := want != "" && r.Outcome != "repaired" && want == r.ISBN
	for _, c := range r.Candidates {
		if r.Outcome != "repaired" && want != "" && c.ISBN == want {
			ok, r.Source = true, c.Source
		}
	}
	if !ok {
		return nil, platform.Invalid("not_offered", "Choose one of the editions in the report.")
	}
	it, err := s.Catalog.Get(ctx, a, itemID)
	if err != nil {
		return nil, err
	}
	var ids []catalog.Identifier
	for _, x := range it.Identifiers {
		if x.Kind != "isbn13" && x.Kind != "isbn10" {
			ids = append(ids, x)
		}
	}
	c, _ := lookup.Normalize(want)
	ids = append(ids, catalog.Identifier{Kind: "isbn13", Value: c.ISBN13})
	if c.ISBN10 != "" {
		ids = append(ids, catalog.Identifier{Kind: "isbn10", Value: c.ISBN10})
	}
	ex := map[string]any{}
	_ = json.Unmarshal(it.Extra, &ex)
	delete(ex, "import_problem")
	ex["import_isbn_repaired"] = map[string]string{"from": r.Imported, "to": c.ISBN13, "source": r.Source, "how": "accepted"}
	b, _ := json.Marshal(ex)
	raw := json.RawMessage(b)
	if _, err := s.Catalog.Update(ctx, a, itemID, it.Version, catalog.ItemPatch{Identifiers: &ids, Extra: &raw}); err != nil {
		return nil, err
	}
	r.Outcome, r.ISBN, r.How, r.Candidates = "repaired", c.ISBN13, "accepted", nil
	if err := s.saveRepair(ctx, batchID, itemID, &r); err != nil {
		return nil, err
	}
	// fill the item's missing data from the right edition, in the queue
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE import_item SET enriched_at=NULL, result=NULL WHERE batch_id=? AND item_id=? AND created=1`, batchID, itemID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE import_batch SET state='running' WHERE id=? AND state IN ('done','running')`, batchID); err != nil {
		return nil, err
	}
	if err := s.Jobs.EnqueueTx(ctx, tx, "import_enrich", map[string]string{"batch_id": batchID, "item_id": itemID}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.Jobs.Wake()
	row := &ReportRow{ItemID: itemID, Title: it.Title, Authors: strings.Join(authorsOf(it), "; "), Repair: r}
	_ = s.DB.R.QueryRowContext(ctx, `SELECT row FROM import_item WHERE batch_id=? AND item_id=? AND created=1`, batchID, itemID).Scan(&row.Row)
	return row, nil
}
