package lookup

import (
	"context"
	"slices"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// Distributor says what a company's barcodes usually are, from the GS1
// company prefix (ADD-190). Polish DVDs, for example, are in no open
// database by barcode, but the distributor's other discs are, so the app can
// go straight to a cover photo with films chosen.
type Distributor struct {
	Prefix  string           `json:"prefix"`            // the company prefix asked (7 digits)
	Family  mediatype.Family `json:"family,omitempty"`  // music or film, when most releases agree
	Labels  []string         `json:"labels,omitempty"`  // most frequent labels, at most 3
	Seen    int              `json:"seen"`              // releases looked at
	Country string           `json:"country,omitempty"` // GS1 country of the prefix (ADD-200)
	Sources []string         `json:"sources,omitempty"`
}

// DistributorMajority: share of releases one family needs (in percent).
const DistributorMajority = 60

// Distributor asks the sources with a PrefixSurvey about the code's company
// prefix; nil for book codes (ISBN, ISSN) and when no source knows the
// prefix. Answers are cached by the fetcher like any other request.
func (s *Service) Distributor(ctx context.Context, c Code) *Distributor {
	if c.EAN13 == "" || c.ISBN13 != "" || c.ISSN != "" || strings.HasPrefix(c.EAN13, "97") {
		return nil
	}
	prefix := c.EAN13[:7]
	var chain []string
	for _, p := range s.Providers {
		if _, ok := p.(PrefixSurvey); ok {
			chain = append(chain, p.Info().Name)
		}
	}
	if len(chain) == 0 {
		return nil
	}
	tmp := &Result{Attempts: []Attempt{}}
	if _, err := s.run(ctx, tmp, s.Ordered(ctx, chain), func(ctx context.Context, p Provider, key string) ([]Record, error) {
		return p.(PrefixSurvey).Survey(ctx, s.Fetcher, prefix, key)
	}); err != nil {
		return nil
	}
	recs := append(slices.Clone(tmp.records), tmp.Others...)
	d := summarise(prefix, recs)
	if gc, ok := GS1CountryOf(c.EAN13); ok {
		if d == nil {
			d = &Distributor{Prefix: prefix}
		}
		d.Country = gc.Code
	}
	return d
}

// summarise counts families and labels of the releases found.
func summarise(prefix string, recs []Record) *Distributor {
	if len(recs) == 0 {
		return nil
	}
	d := &Distributor{Prefix: prefix, Seen: len(recs)}
	fam := map[mediatype.Family]int{}
	lab := map[string]int{}
	for _, r := range recs {
		if f := r.Family(); f == mediatype.Music || f == mediatype.Film {
			fam[f]++
		}
		if l := strings.TrimSpace(r.Publisher); l != "" {
			lab[l]++
		}
		if !slices.Contains(d.Sources, r.Source) {
			d.Sources = append(d.Sources, r.Source)
		}
	}
	for f, n := range fam {
		if n*100 >= len(recs)*DistributorMajority {
			d.Family = f
		}
	}
	for l := range lab {
		d.Labels = append(d.Labels, l)
	}
	slices.SortFunc(d.Labels, func(a, b string) int {
		if lab[a] != lab[b] {
			return lab[b] - lab[a]
		}
		return strings.Compare(a, b)
	})
	if len(d.Labels) > 3 {
		d.Labels = d.Labels[:3]
	}
	return d
}
