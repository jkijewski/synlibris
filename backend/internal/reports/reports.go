// Package reports adds up the library for the web UI's Reports page
// (SRCH-060..090: basic reports only). It asks the
// catalogue and lending services and owns no tables.
package reports

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/exchange"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lending"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Names of the reports, in the order of the Reports page.
var Names = []string{"lent_out", "borrowed", "friends", "genre", "year", "language", "media", "missing", "added", "location", "people", "value"}

var titles = map[string]string{
	"lent_out": "Lent out now", "borrowed": "Borrowed now", "friends": "Loans per friend",
	"genre": "By genre", "year": "By publication year", "language": "By language", "media": "By media type",
	"missing": "Missing data", "added": "Added per month", "location": "By location", "people": "Top authors and artists", "value": "Value by media type",
}

// Column kinds tell the web UI how to show a cell.
const (
	Text  = "text"
	Count = "count"
	Date  = "date"
	Money = "money"
)

// Column is one column of a report.
type Column struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

// Row is one line; Filter (library list filters), Item or Friend say where
// a click on it goes. Rows of the year report hold their years.
type Row struct {
	Cells    []any             `json:"cells"`
	Filter   map[string]string `json:"filter,omitempty"`
	Item     string            `json:"item,omitempty"`
	Friend   string            `json:"friend,omitempty"`
	Missing  []string          `json:"missing,omitempty"`
	Children []Row             `json:"children,omitempty"`
}

// Report is one report as the page shows it.
type Report struct {
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Columns  []Column `json:"columns"`
	Rows     []Row    `json:"rows"`
	Total    int      `json:"total"`              // items (or loans, copies) the report covers
	Currency string   `json:"currency,omitempty"` // value report
	Note     string   `json:"note,omitempty"`
}

// Query picks what a report covers: the library list's media and status
// filters ("" = every media type; status "" = current, as the Library).
type Query struct {
	Name   string
	Media  string
	Status string
}

// Service makes the reports.
type Service struct {
	Catalog  *catalog.Service
	Lending  *lending.Service
	Clock    platform.Clock
	Currency func(context.Context) string
}

// TopPeople is how many makers the people report lists.
const TopPeople = 50

// Make builds one report. Owner only: reports are in the web UI.
func (s *Service) Make(ctx context.Context, a identity.Actor, q Query) (*Report, error) {
	if a.Role != identity.RoleOwner {
		return nil, platform.Forbidden("Only the owner sees reports.")
	}
	title, ok := titles[q.Name]
	if !ok {
		return nil, platform.NotFound("No such report.")
	}
	if q.Status == "" {
		q.Status = "current"
	}
	r := &Report{Name: q.Name, Title: title, Rows: []Row{}}
	var err error
	switch q.Name {
	case "lent_out", "borrowed", "friends":
		err = s.loans(ctx, a, q, r)
	default:
		var items []catalog.ReportItem
		items, err = s.Catalog.ReportItems(ctx, a, q.Status, q.Media)
		if err == nil {
			s.library(ctx, q, r, items)
		}
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

func mediaLabel(name string) string {
	if t, ok := mediatype.Get(name); ok {
		return t.Label
	}
	return name
}

// LanguageName names a language code ("pol", "pl", "en-GB"); other text
// stays as it is.
func LanguageName(code string) string {
	code = strings.TrimSpace(code)
	if code == "" || len(code) > 12 {
		return code
	}
	tag, err := language.Parse(code)
	if err != nil {
		return code
	}
	if n := display.English.Tags().Name(tag); n != "" {
		return n
	}
	return code
}

func (s *Service) loans(ctx context.Context, a identity.Actor, q Query, r *Report) error {
	lq := lending.Query{State: "all"}
	switch q.Name {
	case "lent_out":
		lq = lending.Query{Direction: lending.Out}
	case "borrowed":
		lq = lending.Query{Direction: lending.In}
	}
	ls, err := s.Lending.List(ctx, a, lq)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(ls))
	for _, l := range ls {
		ids = append(ids, l.ItemID)
	}
	media, err := s.Catalog.MediaOf(ctx, ids)
	if err != nil {
		return err
	}
	types := map[string]bool{}
	if fam, ok := strings.CutPrefix(q.Media, "family:"); ok {
		for _, t := range mediatype.Of(mediatype.Family(fam)) {
			types[t] = true
		}
	} else if q.Media != "" {
		types[q.Media] = true
	}
	keep := ls[:0]
	for _, l := range ls {
		if len(types) == 0 || types[media[l.ItemID]] {
			keep = append(keep, l)
		}
	}
	ls = keep
	if q.Name != "friends" {
		who := "Lent to"
		if q.Name == "borrowed" {
			who = "Borrowed from"
		}
		r.Columns = []Column{{"title", "Title", Text}, {"media", "Media", Text}, {"friend", who, Text}, {"since", "Since", Date},
			{"due", "Due", Date}, {"overdue", "Days overdue", Count}}
		for _, l := range ls {
			var over any
			if l.DaysLeft != nil && *l.DaysLeft < 0 {
				over = -*l.DaysLeft
			}
			r.Rows = append(r.Rows, Row{Cells: []any{l.Title, mediaLabel(media[l.ItemID]), l.FriendName, l.StartedOn, l.DueOn, over}, Item: l.ItemID, Friend: l.FriendID})
		}
		r.Total = len(ls)
		return nil
	}
	type tally struct {
		id, name                   string
		lentNow, lent, borrowedNow int
		borrowed                   int
		last                       string
	}
	by := map[string]*tally{}
	for _, l := range ls {
		t := by[l.FriendID]
		if t == nil {
			t = &tally{id: l.FriendID, name: l.FriendName}
			by[l.FriendID] = t
		}
		open := l.ReturnedAt == ""
		if l.Direction == lending.Out {
			t.lent++
			if open {
				t.lentNow++
			}
		} else {
			t.borrowed++
			if open {
				t.borrowedNow++
			}
		}
		if l.StartedOn > t.last {
			t.last = l.StartedOn
		}
	}
	list := make([]*tally, 0, len(by))
	for _, t := range by {
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].lent+list[i].borrowed != list[j].lent+list[j].borrowed {
			return list[i].lent+list[i].borrowed > list[j].lent+list[j].borrowed
		}
		return platform.SortKey(list[i].name) < platform.SortKey(list[j].name)
	})
	r.Columns = []Column{{"friend", "Friend", Text}, {"lent_now", "Has ours now", Count}, {"lent", "Lent to them", Count},
		{"borrowed_now", "We have theirs now", Count}, {"borrowed", "Borrowed from them", Count}, {"last", "Last loan", Date}}
	r.Note = "Lent to them and Borrowed from them count every loan, returned ones included."
	for _, t := range list {
		r.Rows = append(r.Rows, Row{Cells: []any{t.name, t.lentNow, t.lent, t.borrowedNow, t.borrowed, t.last}, Friend: t.id})
	}
	r.Total = len(ls)
	return nil
}

// group counts items under keys; a key's label is its most common spelling.
type group struct {
	key, label string
	n          int
	spellings  map[string]int
	value      float64
	withValue  int
	copies     int
}

type groups map[string]*group

func (gs groups) add(key, label string) *group {
	g := gs[key]
	if g == nil {
		g = &group{key: key, spellings: map[string]int{}}
		gs[key] = g
	}
	g.n++
	g.spellings[label]++
	return g
}

// sorted lists the groups largest first, then A–Z.
func (gs groups) sorted() []*group {
	out := make([]*group, 0, len(gs))
	for _, g := range gs {
		best := -1
		for sp, n := range g.spellings {
			if n > best || (n == best && sp < g.label) {
				g.label, best = sp, n
			}
		}
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].n != out[j].n {
			return out[i].n > out[j].n
		}
		return platform.SortKey(out[i].label) < platform.SortKey(out[j].label)
	})
	return out
}

func (s *Service) library(ctx context.Context, q Query, r *Report, items []catalog.ReportItem) {
	r.Total = len(items)
	itemsCol := Column{"items", "Items", Count}
	switch q.Name {
	case "genre":
		gs := groups{}
		none := 0
		for _, it := range items {
			seen := map[string]bool{}
			for _, g := range it.Genres {
				k := catalog.GenreKey(g)
				if k == "" || seen[k] {
					continue
				}
				seen[k] = true
				gs.add(k, g)
			}
			if len(seen) == 0 {
				none++
			}
		}
		r.Columns = []Column{{"genre", "Genre", Text}, itemsCol}
		for _, g := range gs.sorted() {
			r.Rows = append(r.Rows, Row{Cells: []any{g.label, g.n}, Filter: map[string]string{"genre": g.label}})
		}
		if none > 0 {
			r.Rows = append(r.Rows, Row{Cells: []any{"No genre", none}, Filter: map[string]string{"genre": "none"}})
		}
		r.Note = "Genres come from the catalogues, so one book can count under several genres, and catalogues name genres differently."
	case "year":
		years := map[int]int{}
		none := 0
		for _, it := range items {
			if it.Year > 0 {
				years[it.Year]++
			} else {
				none++
			}
		}
		decades := map[int]*Row{}
		var keys []int
		for y := range years {
			d := y / 10 * 10
			if decades[d] == nil {
				decades[d] = &Row{Cells: []any{strconv.Itoa(d) + "s", "", 0},
					Filter: map[string]string{"year_from": strconv.Itoa(d), "year_to": strconv.Itoa(d + 9)}}
				keys = append(keys, d)
			}
		}
		sort.Sort(sort.Reverse(sort.IntSlice(keys)))
		var ys []int
		for y := range years {
			ys = append(ys, y)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(ys)))
		for _, y := range ys {
			d := decades[y/10*10]
			d.Cells[2] = d.Cells[2].(int) + years[y]
			d.Children = append(d.Children, Row{Cells: []any{d.Cells[0], strconv.Itoa(y), years[y]},
				Filter: map[string]string{"year_from": strconv.Itoa(y), "year_to": strconv.Itoa(y)}})
		}
		r.Columns = []Column{{"decade", "Decade", Text}, {"year", "Year", Text}, itemsCol}
		for _, d := range keys {
			r.Rows = append(r.Rows, *decades[d])
		}
		if none > 0 {
			r.Rows = append(r.Rows, Row{Cells: []any{"No year", "", none}, Filter: map[string]string{"year": "none"}})
		}
	case "language":
		gs := groups{}
		none := 0
		for _, it := range items {
			if it.Language == "" {
				none++
				continue
			}
			gs.add(strings.ToLower(it.Language), it.Language)
		}
		r.Columns = []Column{{"language", "Language", Text}, {"code", "Code", Text}, itemsCol}
		for _, g := range gs.sorted() {
			// a language stored as two spellings ("pol", "POL") links to the common one
			r.Rows = append(r.Rows, Row{Cells: []any{LanguageName(g.label), g.label, g.n}, Filter: map[string]string{"language": g.label}})
		}
		if none > 0 {
			r.Rows = append(r.Rows, Row{Cells: []any{"No language", "", none}, Filter: map[string]string{"language": "none"}})
		}
	case "media":
		gs := groups{}
		for _, it := range items {
			g := gs.add(it.Media, it.Media)
			g.copies += len(it.Copies)
		}
		r.Columns = []Column{{"family", "Kind", Text}, {"media", "Media type", Text}, itemsCol, {"copies", "Copies", Count}}
		for _, g := range gs.sorted() {
			fam := ""
			for _, f := range mediatype.Families() {
				if f.Name == mediatype.FamilyOf(g.key) {
					fam = f.Label
				}
			}
			r.Rows = append(r.Rows, Row{Cells: []any{fam, mediaLabel(g.key), g.n, g.copies}, Filter: map[string]string{"media": g.key}})
		}
	case "missing":
		counts := map[string]int{}
		r.Columns = []Column{{"title", "Title", Text}, {"media", "Media", Text}, {"missing", "Missing", Text}}
		labels := map[string]string{"cover": "cover", "code": "ISBN/EAN", "year": "year", "genre": "genre"}
		for _, it := range items {
			m := it.Missing()
			if len(m) == 0 {
				continue
			}
			words := make([]string, len(m))
			for i, k := range m {
				counts[k]++
				words[i] = labels[k]
			}
			r.Rows = append(r.Rows, Row{Cells: []any{it.Title, mediaLabel(it.Media), strings.Join(words, ", ")}, Item: it.ID, Missing: m})
		}
		r.Note = fmt.Sprintf("Without a cover: %d · without ISBN/EAN: %d · without a year: %d · without a genre: %d",
			counts["cover"], counts["code"], counts["year"], counts["genre"])
	case "added":
		gs := groups{}
		for _, it := range items {
			if len(it.AddedAt) >= 7 {
				gs.add(it.AddedAt[:7], it.AddedAt[:7])
			}
		}
		var list []*group
		for _, g := range gs {
			g.label = g.key
			list = append(list, g)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].key > list[j].key })
		r.Columns = []Column{{"month", "Month", Text}, itemsCol}
		for _, g := range list {
			label := g.key
			if t, err := time.Parse("2006-01", g.key); err == nil {
				label = t.Format("January 2006")
			}
			r.Rows = append(r.Rows, Row{Cells: []any{label, g.n}, Filter: map[string]string{"added": g.key}})
		}
	case "location":
		gs := groups{}
		none := 0
		for _, it := range items {
			seen := map[string]bool{}
			for _, c := range it.Copies {
				if c.LocationID == "" {
					none++
					continue
				}
				g := gs.add(c.LocationID, c.Location)
				g.copies++
				if !seen[c.LocationID] {
					seen[c.LocationID] = true
				} else {
					g.n-- // items, not copies
				}
			}
		}
		r.Columns = []Column{{"location", "Location", Text}, itemsCol, {"copies", "Copies", Count}}
		for _, g := range gs.sorted() {
			r.Rows = append(r.Rows, Row{Cells: []any{g.label, g.n, g.copies}, Filter: map[string]string{"location": g.key}})
		}
		if none > 0 {
			r.Rows = append(r.Rows, Row{Cells: []any{"No location", nil, none}, Filter: map[string]string{"location": "none"}})
		}
		r.Note = "Locations are per copy; an item with copies in two places counts in both."
	case "people":
		gs := groups{}
		for _, it := range items {
			seen := map[string]bool{}
			for _, p := range it.Makers {
				k := catalog.PersonKey(p)
				if k == "" || seen[k] {
					continue
				}
				seen[k] = true
				gs.add(k, p)
			}
		}
		r.Columns = []Column{{"person", "Author / artist / director", Text}, itemsCol}
		for i, g := range gs.sorted() {
			if i == TopPeople {
				break
			}
			r.Rows = append(r.Rows, Row{Cells: []any{g.label, g.n}, Filter: map[string]string{"person": g.label}})
		}
	case "value":
		gs := groups{}
		var all group
		for _, it := range items {
			g := gs.add(it.Media, it.Media)
			for _, c := range it.Copies {
				g.copies++
				all.copies++
				if c.Value != nil {
					g.withValue++
					g.value += *c.Value
					all.withValue++
					all.value += *c.Value
				}
			}
		}
		r.Currency = s.Currency(ctx)
		r.Columns = []Column{{"media", "Media type", Text}, {"copies", "Copies", Count}, {"with_value", "Copies with a value", Count}, {"value", "Value", Money}}
		for _, g := range gs.sorted() {
			r.Rows = append(r.Rows, Row{Cells: []any{mediaLabel(g.key), g.copies, g.withValue, round2(g.value)}, Filter: map[string]string{"media": g.key}})
		}
		if len(gs) > 1 {
			r.Rows = append(r.Rows, Row{Cells: []any{"All", all.copies, all.withValue, round2(all.value)}})
		}
		r.Note = "Only copies with an entered current value count; there is no currency conversion."
	}
}

func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }

// Table flattens a report for CSV and XLSX: a row with children (a decade)
// is written as its children.
func (r *Report) Table() exchange.Table {
	t := exchange.Table{}
	for _, c := range r.Columns {
		h := c.Label
		if c.Kind == Money && r.Currency != "" {
			h += " (" + r.Currency + ")"
		}
		t.Header = append(t.Header, h)
	}
	var add func(rows []Row)
	add = func(rows []Row) {
		for _, row := range rows {
			if len(row.Children) > 0 {
				add(row.Children)
				continue
			}
			t.Rows = append(t.Rows, row.Cells)
		}
	}
	add(r.Rows)
	return t
}

// FileName is the download name of a report.
func (s *Service) FileName(name, ext string) string {
	return "synlibris-report-" + strings.ReplaceAll(name, "_", "-") + "-" + s.Clock.Now().Format("2006-01-02") + "." + ext
}
