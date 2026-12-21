package lookup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// BN is the Biblioteka Narodowa catalogue (data.bn.org.pl, CC0, no key).
type BN struct{}

func (BN) Info() Info {
	return Info{Name: "bn", Label: "Biblioteka Narodowa", Hosts: []string{"data.bn.org.pl"}, TestCode: "9788381962469", Rank: 10,
		Media: []mediatype.Family{mediatype.Book, mediatype.Music, mediatype.Film}}
}

type bnResponse struct {
	Bibs []struct {
		ID              int64  `json:"id"`
		Title           string `json:"title"`
		Author          string `json:"author"`
		Publisher       string `json:"publisher"`
		PublicationYear string `json:"publicationYear"`
		Language        string `json:"language"`
		AudienceGroup   string `json:"audienceGroup"`
		LangOfOriginal  string `json:"languageOfOriginal"`
		Marc            struct {
			Leader string                       `json:"leader"`
			Fields []map[string]json.RawMessage `json:"fields"`
		} `json:"marc"`
	} `json:"bibs"`
}

func parseBN(b []byte) ([]Record, error) {
	var resp bnResponse
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	var out []Record
	for _, bib := range resp.Bibs {
		m := marcRecord{Control: map[string]string{"leader": bib.Marc.Leader}}
		for _, f := range bib.Marc.Fields {
			for tag, raw := range f {
				var s string
				if json.Unmarshal(raw, &s) == nil {
					m.Control[tag] = s
					continue
				}
				var d struct {
					Ind2 string              `json:"ind2"`
					Subs []map[string]string `json:"subfields"`
				}
				if json.Unmarshal(raw, &d) != nil {
					continue
				}
				mf := marcField{Tag: tag, Ind2: d.Ind2}
				for _, sf := range d.Subs {
					for k, v := range sf {
						mf.Subs = append(mf.Subs, [2]string{k, v})
					}
				}
				m.Fields = append(m.Fields, mf)
			}
		}
		r := m.toRecord("bn")
		r.SourceID = strconv.FormatInt(bib.ID, 10)
		if r.Title == "" {
			r.Title = trimPunct(bib.Title)
		}
		if r.Publisher == "" {
			r.Publisher = trimPunct(bib.Publisher)
		}
		if r.Year == 0 {
			r.Year = firstYear(bib.PublicationYear)
		}
		if r.Language == "" {
			r.Language = normLang(bib.Language)
		}
		r.Identifiers["bn_id"] = r.SourceID
		if r.Audience == "" {
			r.Audience = strings.TrimSpace(bib.AudienceGroup)
		}
		if r.OriginalLanguage == "" && bib.LangOfOriginal != "" {
			if l := normLang(bib.LangOfOriginal); l != "" {
				r.OriginalLanguage = l
			} else {
				r.OriginalLanguage = bib.LangOfOriginal
			}
		}
		if r.OriginalLanguage == r.Language { // BN fills it for originals too
			r.OriginalLanguage = ""
		}
		if mms := m.Control["009"]; mms != "" {
			r.Links = map[string]string{"bn": "https://katalogi.bn.org.pl/discovery/fulldisplay?docid=alma" + mms + "&vid=48OMNIS_NLOP:48OMNIS_NLOP"}
		}
		out = append(out, r)
	}
	return out, nil
}

func (p BN) get(ctx context.Context, f Fetcher, query string) ([]Record, error) {
	st, b, err := f.Get(ctx, p.Info().Name, "https://data.bn.org.pl/api/institutions/bibs.json?"+query, nil)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("BN", st)
	}
	return parseBN(b)
}

// Lookup asks for the ISBN-13, then the ISBN-10 (older records store that
// form); a code without ISBN/ISSN is tried as printed (shop EAN).
func (p BN) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	forms := []string{c.ISBN13, c.ISBN10, c.ISSN}
	if c.ISBN13 == "" && c.ISSN == "" {
		forms = append(forms, c.EAN13)
	}
	for _, form := range forms {
		if form == "" {
			continue
		}
		recs, err := p.get(ctx, f, "limit=5&isbnIssn="+url.QueryEscape(form))
		if err != nil || len(recs) > 0 {
			return recs, err
		}
	}
	return nil, nil
}

// LookupCatNo finds a record or film by its catalogue number (MARC 028),
// which BN stores instead of the barcode (design 09); BN's isbnIssn index
// holds it. Each spelling is one request (ADD-140).
func (p BN) LookupCatNo(ctx context.Context, f Fetcher, catno, _ string) ([]Record, error) {
	for _, v := range CatNoVariants(catno) {
		recs, err := p.get(ctx, f, "limit=5&isbnIssn="+url.QueryEscape(v))
		if err != nil || len(recs) > 0 {
			return recs, err
		}
	}
	return nil, nil
}

// BN answers a title search in the order records entered its catalogue, not
// by relevance: a well-known title fills the first pages with 1990s records,
// and older editions (1979) come pages later. So up to
// bnSearchPages pages of 100 are read, only records whose title is the
// searched title are kept (not translations, studies or "Żywa lalka"), the
// volumes of one edition are shown once, exact titles first, newest first.
const (
	bnSearchPages = 5
	bnSearchKeep  = 60
)

// Search by title and author.
func (p BN) Search(ctx context.Context, f Fetcher, q SearchQuery, _ string) ([]Record, error) {
	v := url.Values{"limit": {"100"}}
	title := q.Title
	if title == "" {
		title = q.Text
	}
	if title != "" {
		v.Set("title", title)
	}
	if q.Author != "" {
		v.Set("author", q.Author)
	}
	u := "https://data.bn.org.pl/api/institutions/bibs.json?" + v.Encode()
	var all []Record
	for page := 0; page < bnSearchPages && u != ""; page++ {
		st, b, err := f.Get(ctx, p.Info().Name, u, nil)
		if err != nil {
			if len(all) > 0 { // keep what the first pages gave
				break
			}
			return nil, err
		}
		if st != 200 {
			if len(all) > 0 {
				break
			}
			return nil, errHTTP("BN", st)
		}
		recs, err := parseBN(b)
		if err != nil {
			return nil, err
		}
		all = append(all, recs...)
		var next struct {
			NextPage string `json:"nextPage"`
		}
		_ = json.Unmarshal(b, &next)
		if len(recs) == 0 || !strings.HasPrefix(next.NextPage, "https://data.bn.org.pl/") {
			break
		}
		u = next.NextPage
	}
	return rankByTitle(all, title, bnSearchKeep), nil
}

// rankByTitle keeps the records whose title is the searched title (exact
// first, then titles that begin with it), one per edition (year, publisher),
// newest first, at most keep. When no title matches, the first keep records are returned
// as they came.
func rankByTitle(recs []Record, title string, keep int) []Record {
	want := normTitle(title)
	var exact, prefix []Record
	seen := map[string]bool{}
	for _, r := range recs {
		t := normTitle(r.Title)
		if want == "" || t == "" {
			continue
		}
		rank := 0
		switch {
		case t == want:
			rank = 1
		case strings.HasPrefix(t, want+" "):
			rank = 2
		default:
			continue
		}
		ed := fmt.Sprint(rank, "\x00", r.Year, "\x00", strings.ToLower(r.Publisher))
		if seen[ed] {
			continue
		}
		seen[ed] = true
		if rank == 1 {
			exact = append(exact, r)
		} else {
			prefix = append(prefix, r)
		}
	}
	// newest first within each group, records without a year last
	for _, g := range [][]Record{exact, prefix} {
		sort.SliceStable(g, func(i, j int) bool { return g[i].Year > g[j].Year })
	}
	out := append(exact, prefix...)
	if len(out) == 0 {
		out = recs
	}
	if len(out) > keep {
		out = out[:keep]
	}
	return out
}

// normTitle lowercases a title and keeps only letters and digits, single
// spaces between words.
func normTitle(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
		} else {
			space = true
		}
	}
	return b.String()
}
