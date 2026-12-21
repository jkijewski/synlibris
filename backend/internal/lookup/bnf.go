package lookup

import (
	"context"
	"encoding/xml"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// BnF is the Bibliothèque nationale de France SRU service (Licence Ouverte).
type BnF struct{}

func (BnF) Info() Info {
	return Info{Name: "bnf", Label: "Bibliothèque nationale de France", Hosts: []string{"catalogue.bnf.fr"}, TestCode: "9782070612758", Rank: 40,
		Media: []mediatype.Family{mediatype.Book, mediatype.Music, mediatype.Film}}
}

func parseBnF(b []byte) ([]Record, error) {
	var resp struct {
		Records []struct {
			ID   string `xml:"recordIdentifier"`
			Data struct {
				DC struct {
					Titles       []string `xml:"title"`
					Creators     []string `xml:"creator"`
					Contributors []string `xml:"contributor"`
					Publishers   []string `xml:"publisher"`
					Dates        []string `xml:"date"`
					Descriptions []string `xml:"description"`
					Formats      []string `xml:"format"`
					Types        []string `xml:"type"`
					Languages    []string `xml:"language"`
					Identifiers  []string `xml:"identifier"`
				} `xml:"dc"`
			} `xml:"recordData"`
		} `xml:"records>record"`
	}
	if err := xml.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	var out []Record
	for _, rec := range resp.Records {
		dc := rec.Data.DC
		r := Record{Source: "bnf", SourceID: rec.ID, Identifiers: map[string]string{}}
		r.MediaType = bnfMediaType(dc.Types, dc.Formats)
		if len(dc.Titles) > 0 {
			t := dc.Titles[0]
			if i := strings.Index(t, " / "); i > 0 {
				t = t[:i]
			}
			t = reGMD.ReplaceAllString(t, "") // "[Images animées]", "[Enregistrement sonore]"
			if i := strings.Index(t, " : "); i > 0 {
				r.Subtitle = strings.TrimSpace(t[i+3:])
				t = t[:i]
			}
			r.Title = strings.TrimSpace(t)
		}
		add := func(s, role string) {
			if i := strings.LastIndex(s, "). "); i > 0 {
				s = s[:i+1]
			}
			if n := personName(s); n != "" {
				r.People = append(r.People, Person{Name: n, Role: role})
			}
		}
		for _, c := range dc.Creators {
			add(c, "author")
		}
		for _, c := range dc.Contributors {
			role := "author"
			if strings.Contains(strings.ToLower(c), "tradu") {
				role = "translator"
			} else if strings.Contains(strings.ToLower(c), "illustr") {
				role = "illustrator"
			}
			add(c, role)
		}
		if len(dc.Publishers) > 0 {
			p := dc.Publishers[0]
			if i := strings.Index(p, " ("); i > 0 {
				r.Place = strings.Trim(p[i+2:], ")")
				p = p[:i]
			}
			r.Publisher = strings.TrimSpace(p)
		}
		if len(dc.Dates) > 0 {
			r.Year = firstYear(dc.Dates[0])
		}
		for _, d := range dc.Descriptions {
			if after, ok := strings.CutPrefix(d, "Collection : "); ok {
				s := after
				if i := strings.Index(s, " ; "); i > 0 {
					r.Series, r.SeriesNumber = s[:i], strings.TrimSpace(s[i+3:])
				} else {
					r.Series = s
				}
			}
		}
		if len(dc.Formats) > 0 {
			if fam := r.Family(); fam == mediatype.Music || fam == mediatype.Film {
				r.Format = strings.TrimSpace(dc.Formats[0])
				if m := reMinutes.FindStringSubmatch(r.Format); m != nil {
					r.Runtime, _ = strconv.Atoi(m[1])
				}
			} else {
				r.Pages = firstPages(dc.Formats[0])
			}
		}
		if len(dc.Languages) > 0 {
			r.Language = normLang(dc.Languages[0])
		}
		for _, id := range dc.Identifiers {
			if strings.HasPrefix(id, "https://catalogue.bnf.fr/") || strings.HasPrefix(id, "http://catalogue.bnf.fr/") {
				r.Links = map[string]string{"bnf": strings.Replace(id, "http://", "https://", 1)}
			}
			if after, ok := strings.CutPrefix(id, "ISBN "); ok {
				if c, ok := Normalize(after); ok && c.ISBN13 != "" {
					r.Identifiers["isbn13"] = c.ISBN13
				}
			}
		}
		out = append(out, r)
	}
	return out, nil
}

var reGMD = regexp.MustCompile(`\s*\[[^\]]*\]`)

// bnfMediaType reads BnF's document type ("texte imprimé", "enregistrement
// sonore", "image animée") and the extent ("1 disque compact", "1 disque
// microsillon", "1 DVD vidéo", "1 vidéocassette").
func bnfMediaType(types, formats []string) string {
	t := strings.ToLower(strings.Join(types, " "))
	f := strings.ToLower(strings.Join(formats, " "))
	switch {
	case strings.Contains(t, "sonore"):
		switch {
		case strings.Contains(f, "microsillon") || strings.Contains(f, "33 t") || strings.Contains(f, "45 t"):
			return "vinyl"
		case strings.Contains(f, "cassette"):
			return "cassette"
		}
		return "cd"
	case strings.Contains(t, "image animée") || strings.Contains(t, "vidéo"):
		switch {
		case strings.Contains(f, "blu-ray"):
			return "bluray"
		case strings.Contains(f, "vidéocassette") || strings.Contains(f, "vhs"):
			return "vhs"
		}
		return "dvd"
	case strings.Contains(t, "texte"):
		return "book"
	}
	return ""
}

func (p BnF) sru(ctx context.Context, f Fetcher, q string) ([]Record, error) {
	u := "https://catalogue.bnf.fr/api/SRU?version=1.2&operation=searchRetrieve&recordSchema=dublincore&maximumRecords=5&query=" + url.QueryEscape(q)
	st, b, err := f.Get(ctx, p.Info().Name, u, nil)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("BnF", st)
	}
	return parseBnF(b)
}

// Lookup by ISBN or EAN.
func (p BnF) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	if c.ISBN13 != "" {
		return p.sru(ctx, f, `bib.isbn all "`+c.ISBN13+`"`)
	}
	if c.EAN13 != "" {
		return p.sru(ctx, f, `bib.ean all "`+c.EAN13+`"`)
	}
	return nil, nil
}

// Search by title and author.
func (p BnF) Search(ctx context.Context, f Fetcher, q SearchQuery, _ string) ([]Record, error) {
	var parts []string
	if q.Title != "" {
		parts = append(parts, "bib.title all "+cqlQuote(q.Title))
	}
	if q.Author != "" {
		parts = append(parts, "bib.author all "+cqlQuote(q.Author))
	}
	if q.Text != "" && len(parts) == 0 {
		parts = append(parts, "bib.anywhere all "+cqlQuote(q.Text))
	}
	if len(parts) == 0 {
		return nil, nil
	}
	return p.sru(ctx, f, strings.Join(parts, " and "))
}
