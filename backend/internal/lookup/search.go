package lookup

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Search asks the text-search sources and returns candidates (ADD-130).
// TitleOnlyBelow: when a search with a title and an author (or other words)
// finds fewer records than this, the title alone is searched as well and
// its records are added (ADD-130). Text read from a cover often gives the
// right title but a wrong "author" (a logo, a publisher's name).
const TitleOnlyBelow = 5

// SearchKeep is the most records a search returns: BN alone may give 60
// editions of a well-known title (ADD-130).
const SearchKeep = 80

// Search is a text search at the sources (ADD-130). Records come in chain
// order, deduplicated by ISBN, at most SearchKeep.
func (s *Service) Search(ctx context.Context, q SearchQuery) ([]Record, []Attempt, error) {
	q.Title, q.Author, q.Text = strings.TrimSpace(q.Title), strings.TrimSpace(q.Author), strings.TrimSpace(q.Text)
	if q.Title == "" && q.Author == "" && q.Text == "" {
		return nil, nil, platform.Invalid("empty_query", "Type a title or an author.")
	}
	if q.Media == mediatype.Book {
		q.Media = ""
	}
	if q.Media != "" && !slices.ContainsFunc(mediatype.Families(), func(f mediatype.FamilyInfo) bool { return f.Name == q.Media }) {
		return nil, nil, platform.Invalid("bad_media", "Search for books, music or films.")
	}
	t0 := time.Now()
	// all rounds together stay within the phone's wait (APP-110)
	ctx, cancel := context.WithTimeout(ctx, LookupBudget)
	defer cancel()
	all, attempts, err := s.firstRound(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	// the second round only when the first left time for it (APP-110: the
	// phone waits 30 s)
	if q.Title != "" && (q.Author != "" || q.Text != "") && len(all) < TitleOnlyBelow &&
		ctx.Err() == nil && time.Since(t0) < LookupBudget/2 {
		more, att2, err := s.searchOnce(ctx, SearchQuery{Title: q.Title, Media: q.Media})
		if err == nil {
			for i := range att2 {
				att2[i].Label += " (title only)"
			}
			attempts = append(attempts, att2...)
			all = appendNew(all, more)
		}
	}
	// nothing with the title read: the cover may be a CD's or a film's,
	// photographed without a known code, so the music and film sources are
	// asked too (ADD-080, LKP-030)
	if q.Media == "" && q.Title != "" && !nearTitled(all, q.Title) && ctx.Err() == nil && time.Since(t0) < LookupBudget/2 {
		more, att := s.otherMedia(ctx, q)
		attempts = append(attempts, att...)
		all = appendNew(all, more)
	}
	// still nothing with that title: one word may be misread ("BIG TOTAN"
	// for "BIG TOWN"), so the title is asked without its last and without
	// its first word, here and at the music and film sources
	if q.Title != "" && !nearTitled(all, q.Title) && ctx.Err() == nil && time.Since(t0) < LookupBudget/2 {
		more, att := s.shorterTitles(ctx, q)
		attempts = append(attempts, att...)
		all = appendNew(all, more)
	}
	// still little: identify the book by an open-text search over all the
	// words (OCR errors, slogans and word order matter less there), then ask
	// the catalogues with the title and author found (two-step, ADD-130)
	// (books only: the open-text sources hold books)
	if (q.Media == "" || q.Media == mediatype.Book) && len(all) < TitleOnlyBelow && ctx.Err() == nil && time.Since(t0) < LookupBudget/2 {
		more, att4 := s.identify(ctx, q)
		attempts = append(attempts, att4...)
		all = appendNew(all, more)
	}
	// still little: the author's other books (the title may be misread)
	if q.Author != "" && q.Title != "" && len(all) < TitleOnlyBelow && ctx.Err() == nil && time.Since(t0) < LookupBudget/2 {
		more, att3, err := s.searchOnce(ctx, SearchQuery{Author: q.Author, Media: q.Media})
		if err == nil {
			for i := range att3 {
				att3[i].Label += " (author only)"
			}
			attempts = append(attempts, att3...)
			all = appendNew(all, more)
		}
	}
	// a name read without its national letters ("Sobieszczanski"): BN
	// matches letters exactly, so ask again with the spelling another
	// source gave ("Sobieszczański")
	if !s.hasCatalogue(all) && ctx.Err() == nil {
		for _, name := range queryNames(q) {
			if spelled := respell(all, name); spelled != "" {
				more, att, err := s.searchOnce(ctx, SearchQuery{Author: spelled, Media: q.Media})
				if err == nil {
					for i := range att {
						att[i].Label += " (spelled " + spelled + ")"
					}
					attempts = append(attempts, att...)
					all = appendNew(more, all)
				}
				break
			}
		}
	}
	// records whose title is the one read, give or take a misread letter
	// or two, come first
	// and among them, records of the barcode's country (ADD-200)
	all = s.rank(all, q)
	if len(all) > SearchKeep {
		all = all[:SearchKeep]
	}
	if all == nil {
		all = []Record{}
	}
	return withDetails(all), attempts, nil
}

// openText lists the sources that answer a free-text query ranked by
// relevance (Info.OpenText; step 1 of the two-step search), in order.
func (s *Service) openText(ctx context.Context) []string {
	var out []string
	for _, p := range s.Providers {
		if p.Info().OpenText {
			out = append(out, p.Info().Name)
		}
	}
	return s.Ordered(ctx, out)
}

func (s *Service) isOpenText(name string) bool {
	p := s.provider(name)
	return p != nil && p.Info().OpenText
}

// identify runs the two-step search: an open-text query with every word at
// Google Books and Open Library; the best record whose title words were
// (mostly) in the query gives a clean title and author, which the whole chain
// is then asked for. Open-text records come after the catalogue ones.
func (s *Service) identify(ctx context.Context, q SearchQuery) ([]Record, []Attempt) {
	text := strings.Join(strings.Fields(q.Title+" "+q.Author+" "+q.Text), " ")
	if text == "" {
		return nil, nil
	}
	open, attempts, err := s.searchAt(ctx, SearchQuery{Text: text}, s.openText(ctx))
	if err != nil {
		return nil, nil
	}
	for i := range attempts {
		attempts[i].Label += " (all words)"
	}
	words := map[string]bool{}
	for w := range strings.FieldsSeq(normTitle(platform.Fold(text))) {
		words[w] = true
	}
	var picked []Record
	for _, r := range open {
		if titleCovered(r.Title, words) {
			picked = append(picked, r)
		}
	}
	// books by an author whose name was read (the title may be unreadable)
	var byAuthor []Record
	for _, r := range open {
		if len(r.People) > 0 && wordsIn(displayName(r.People[0].Name), words) {
			byAuthor = append(byAuthor, r)
		}
	}
	var out []Record
	seen := map[string]bool{}
	for _, r := range picked {
		if len(seen) == 1 { // the best book only: each round costs seconds
			break
		}
		cq := SearchQuery{Title: r.Title, Author: surname(r), Media: q.Media}
		k := normTitle(cq.Title) + "\x00" + strings.ToLower(cq.Author)
		if seen[k] || ctx.Err() != nil {
			continue
		}
		seen[k] = true
		recs, att, err := s.searchOnce(ctx, cq)
		if err != nil {
			continue
		}
		for i := range att {
			att[i].Label += " (found title)"
		}
		attempts = append(attempts, att...)
		out = appendNew(out, recs)
	}
	return appendNew(appendNew(out, picked), byAuthor), attempts
}

// firstRound is the search as asked; text that looks like a person's name
// and nothing else (a cover whose title was not readable) is searched as a
// title and as an author at once, the reading whose records match first.
func (s *Service) firstRound(ctx context.Context, q SearchQuery) ([]Record, []Attempt, error) {
	if q.Author != "" || q.Text != "" || !nameLike(q.Title) {
		return s.searchOnce(ctx, q)
	}
	var (
		wg           sync.WaitGroup
		tRecs, aRecs []Record
		tAtt, aAtt   []Attempt
		tErr, aErr   error
	)
	wg.Add(2)
	go func() { defer wg.Done(); tRecs, tAtt, tErr = s.searchOnce(ctx, q) }()
	go func() {
		defer wg.Done()
		aRecs, aAtt, aErr = s.searchOnce(ctx, SearchQuery{Author: q.Title, Media: q.Media})
	}()
	wg.Wait()
	if tErr != nil && aErr != nil {
		return nil, nil, tErr
	}
	for i := range aAtt {
		aAtt[i].Label += " (as author)"
	}
	if titleMatched(tRecs, q.Title) {
		return appendNew(tRecs, aRecs), append(tAtt, aAtt...), nil
	}
	return appendNew(aRecs, tRecs), append(aAtt, tAtt...), nil
}

// titleMatched: some record's title contains the searched words.
func titleMatched(recs []Record, title string) bool {
	want := normTitle(platform.Fold(title))
	for _, r := range recs {
		if want != "" && strings.Contains(normTitle(platform.Fold(r.Title)), want) {
			return true
		}
	}
	return false
}

var nameJoiners = map[string]bool{"i": true, "and": true, "&": true, "und": true, "et": true, "y": true, "e": true, "oraz": true}

// nameLike: 2 to 4 capitalised words without digits (up to 7 with a joiner:
// "Chay i Maureen Blyth").
func nameLike(s string) bool {
	w := strings.Fields(s)
	limit := 4
	for i, x := range w {
		if i > 0 && i < len(w)-1 && nameJoiners[strings.ToLower(x)] {
			limit = 7
		}
	}
	if len(w) < 2 || len(w) > limit {
		return false
	}
	for i, x := range w {
		if i > 0 && i < len(w)-1 && nameJoiners[strings.ToLower(x)] {
			continue
		}
		r := []rune(x)
		if !unicode.IsUpper(r[0]) {
			return false
		}
		if slices.ContainsFunc(r, unicode.IsDigit) {
			return false
		}
	}
	return true
}

// queryNames are the person names in a query.
func queryNames(q SearchQuery) []string {
	if q.Author != "" {
		return []string{q.Author}
	}
	if nameLike(q.Title) {
		return []string{q.Title}
	}
	return nil
}

// hasCatalogue: some record comes from a library catalogue, not only from
// Google Books or Open Library.
func (s *Service) hasCatalogue(recs []Record) bool {
	for _, r := range recs {
		if !s.isOpenText(r.Source) {
			return true
		}
	}
	return false
}

// displayName turns "Sobieszczański, Tomasz (1960- )" into
// "Tomasz Sobieszczański".
func displayName(n string) string {
	if i := strings.IndexAny(n, "(0123456789"); i > 0 {
		n = n[:i]
	}
	n = strings.Trim(strings.TrimSpace(n), ".,;")
	if last, first, ok := strings.Cut(n, ","); ok {
		n = strings.TrimSpace(first) + " " + strings.TrimSpace(last)
	}
	return strings.Join(strings.Fields(n), " ")
}

// foldKey: the folded words of a name, sorted ("Blyth, Chay" = "chay blyth").
func foldKey(n string) string {
	w := strings.Fields(normTitle(platform.Fold(n)))
	slices.Sort(w)
	return strings.Join(w, " ")
}

// wordsIn: every word of the name (folded) is among words.
func wordsIn(name string, words map[string]bool) bool {
	w := strings.Fields(normTitle(platform.Fold(name)))
	if len(w) < 2 {
		return false
	}
	for _, x := range w {
		if !words[x] {
			return false
		}
	}
	return true
}

// respell finds the name as a source spells it when it differs from the
// query only in accents or national letters; "" when none does.
func respell(recs []Record, name string) string {
	key := foldKey(name)
	for _, r := range recs {
		for _, p := range r.People {
			d := displayName(p.Name)
			if foldKey(d) == key && !strings.EqualFold(normTitle(d), normTitle(name)) {
				return d
			}
		}
	}
	return ""
}

// titleCovered: at least 60 % of the title's words (folded) were read.
func titleCovered(title string, words map[string]bool) bool {
	tw := strings.Fields(normTitle(platform.Fold(title)))
	if len(tw) == 0 {
		return false
	}
	n := 0
	for _, w := range tw {
		if words[w] {
			n++
		}
	}
	return n*10 >= len(tw)*6
}

// surname of the record's first author: "Blyth, Chay (1940- )" and
// "Chay Blyth" both give "Blyth".
func surname(r Record) string {
	if len(r.People) == 0 {
		return ""
	}
	n := r.People[0].Name
	if i := strings.IndexAny(n, "(0123456789"); i > 0 {
		n = n[:i]
	}
	if i := strings.Index(n, ","); i > 0 {
		return strings.TrimSpace(n[:i])
	}
	f := strings.Fields(n)
	if len(f) == 0 {
		return ""
	}
	return strings.Trim(f[len(f)-1], ".,;")
}

// appendNew adds the records of more that are not in have yet (same ISBN,
// or same source and title when there is no ISBN).
func appendNew(have, more []Record) []Record {
	key := func(r Record) string {
		for _, kind := range []string{"isbn13", "discogs_id", "musicbrainz_id", "tmdb_id"} {
			if k := r.Identifiers[kind]; k != "" {
				return kind + ":" + k
			}
		}
		return r.Source + "\x00" + strings.ToLower(r.Title) + "\x00" + fmt.Sprint(r.Year)
	}
	seen := map[string]bool{}
	for _, r := range have {
		seen[key(r)] = true
	}
	for _, r := range more {
		if k := key(r); !seen[k] {
			seen[k] = true
			have = append(have, r)
		}
	}
	return have
}

func (s *Service) searchOnce(ctx context.Context, q SearchQuery) ([]Record, []Attempt, error) {
	chain := s.Routing.SearchChain(s.home(ctx), q.Media)
	// the catalogues of the barcode's country are asked too (ADD-200)
	if q.Country != "" {
		chain = dedupe(append(slices.Clone(chain), s.Routing.HomeSources(q.Country)...))
	}
	if q.Media != "" { // only sources that hold music (films) are asked
		chain = slices.DeleteFunc(chain, func(n string) bool { p := s.provider(n); return p == nil || !p.Info().Holds(q.Media) })
	}
	return s.searchAt(ctx, q, s.Ordered(ctx, chain))
}

// searchAt asks the sources of chain, in parallel.
func (s *Service) searchAt(ctx context.Context, q SearchQuery, chain []string) ([]Record, []Attempt, error) {
	// only sources with a text search are asked
	chain = slices.DeleteFunc(slices.Clone(chain), func(n string) bool {
		_, ok := s.provider(n).(Searcher)
		return !ok
	})
	res := &Result{Attempts: []Attempt{}}
	outs := make([][]Record, 0)
	var mu sync.Mutex
	_, err := s.run(ctx, res, chain, func(ctx context.Context, p Provider, key string) ([]Record, error) {
		r, err := p.(Searcher).Search(ctx, s.Fetcher, q, key)
		mu.Lock()
		outs = append(outs, r)
		mu.Unlock()
		return r, err
	})
	if err != nil {
		return nil, nil, err
	}
	// interleave by chain order, dedupe by ISBN
	seen := map[string]bool{}
	var all []Record
	for _, src := range chain {
		for _, rs := range outs {
			for _, r := range rs {
				if r.Source != src {
					continue
				}
				k := r.Identifiers["isbn13"]
				if k != "" && seen[k] {
					continue
				}
				if k != "" {
					seen[k] = true
				}
				all = append(all, r)
			}
		}
	}
	return all, res.Attempts, nil
}
