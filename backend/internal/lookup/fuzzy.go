package lookup

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// otherMedia asks the music and the film sources (those not asked for
// books) with the same words, in parallel (ADD-080: a cover photo of a CD
// or a DVD has no family until it is found).
func (s *Service) otherMedia(ctx context.Context, q SearchQuery) ([]Record, []Attempt) {
	fams := []struct {
		f     mediatype.Family
		label string
	}{{mediatype.Music, " (music)"}, {mediatype.Film, " (films)"}}
	recs := make([][]Record, len(fams))
	atts := make([][]Attempt, len(fams))
	var wg sync.WaitGroup
	for i, f := range fams {
		wg.Go(func() {
			mq := SearchQuery{Title: q.Title, Author: q.Author, Text: q.Text, Year: q.Year, Media: f.f, Country: q.Country}
			if f.f == mediatype.Film {
				mq.Author = "" // films are found by title (and year)
			}
			// only the sources a book search does not ask already
			asked := s.Routing.SearchChain(s.home(ctx), "")
			chain := slices.DeleteFunc(s.Routing.SearchChain(s.home(ctx), f.f), func(n string) bool {
				p := s.provider(n)
				return p == nil || !p.Info().Holds(f.f) || slices.Contains(asked, n)
			})
			if len(chain) == 0 {
				return
			}
			r, a, err := s.searchAt(ctx, mq, s.Ordered(ctx, chain))
			if err != nil {
				return
			}
			for j := range a {
				a[j].Label += f.label
			}
			recs[i], atts[i] = r, a
		})
	}
	wg.Wait()
	var out []Record
	var attempts []Attempt
	for i := range fams {
		out = appendNew(out, recs[i])
		attempts = append(attempts, atts[i]...)
	}
	return out, attempts
}

// shorterTitles asks again with the title without its last word and without
// its first word (titles of 3 words or more), for the family asked and, for
// a book search, also music and films.
func (s *Service) shorterTitles(ctx context.Context, q SearchQuery) ([]Record, []Attempt) {
	w := strings.Fields(q.Title)
	if len(w) < 3 {
		return nil, nil
	}
	var out []Record
	var attempts []Attempt
	for _, t := range []string{strings.Join(w[:len(w)-1], " "), strings.Join(w[1:], " ")} {
		if ctx.Err() != nil {
			break
		}
		sq := SearchQuery{Title: t, Author: q.Author, Year: q.Year, Media: q.Media, Country: q.Country}
		recs, att, err := s.searchOnce(ctx, sq)
		if err == nil {
			for i := range att {
				att[i].Label += " (title " + t + ")"
			}
			attempts = append(attempts, att...)
			out = appendNew(out, recs)
		}
		if q.Media == "" {
			more, att2 := s.otherMedia(ctx, sq)
			for i := range att2 {
				att2[i].Label += " (title " + t + ")"
			}
			attempts = append(attempts, att2...)
			out = appendNew(out, more)
		}
		if nearTitled(out, q.Title) {
			break // found with the first shorter title: no more rounds
		}
	}
	return out, attempts
}

// nearTitle: the record's title is the title read, or contains it, or
// differs from it by at most one misread letter in four words' worth (edit
// distance ≤ max(2, length/8)), compared folded.
func nearTitle(recTitle, read string) bool {
	a, b := normTitle(platform.Fold(recTitle)), normTitle(platform.Fold(read))
	if a == "" || b == "" {
		return false
	}
	if strings.Contains(a, b) {
		return true
	}
	// a record title with a subtitle: compare its start
	ra, rb := []rune(a), []rune(b)
	if len(ra) > len(rb)+2 {
		ra = ra[:len(rb)+2]
	}
	return editDistance(string(ra), b) <= max(2, len(rb)/8)
}

// nearTitled: some record's title is near the title read.
func nearTitled(recs []Record, read string) bool {
	return slices.ContainsFunc(recs, func(r Record) bool { return nearTitle(r.Title, read) })
}

// rank orders the records found: titles near the one read first, and
// within both groups the records of the barcode's country (ADD-200) first.
func (s *Service) rank(recs []Record, q SearchQuery) []Record {
	c, hasC := gs1ByCode(q.Country)
	home := s.Routing.HomeSources(q.Country)
	local := func(r Record) bool {
		return hasC && (r.Country == c.Code || r.Language == c.Lang || slices.Contains(home, r.Source))
	}
	score := func(r Record) int {
		n := 0
		if q.Title != "" && nearTitle(r.Title, q.Title) {
			n += 2
		}
		if local(r) {
			n++
		}
		return n
	}
	out := slices.Clone(recs)
	slices.SortStableFunc(out, func(a, b Record) int { return score(b) - score(a) })
	return out
}

// editDistance is the Levenshtein distance in runes.
func editDistance(x, y string) int {
	a, b := []rune(x), []rune(y)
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
