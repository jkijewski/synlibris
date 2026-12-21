package lookup

import (
	"context"
	"net/url"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// DNB is the Deutsche Nationalbibliothek SRU service (CC0, no key).
type DNB struct{}

func (DNB) Info() Info {
	return Info{Name: "dnb", Label: "Deutsche Nationalbibliothek", Hosts: []string{"services.dnb.de"}, TestCode: "9783257229530", Rank: 30,
		Media: []mediatype.Family{mediatype.Book, mediatype.Music, mediatype.Film}}
}

func (p DNB) query(ctx context.Context, f Fetcher, q string) ([]Record, error) {
	u := "https://services.dnb.de/sru/dnb?version=1.1&operation=searchRetrieve&recordSchema=MARC21-xml&maximumRecords=5&query=" + url.QueryEscape(q)
	st, b, err := f.Get(ctx, p.Info().Name, u, nil)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("DNB", st)
	}
	ms, err := parseMARCXML(b)
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, m := range ms {
		r := m.toRecord("dnb")
		r.SourceID = m.Control["001"]
		if r.SourceID != "" {
			r.Identifiers["dnb_id"] = r.SourceID
			r.Links = map[string]string{"dnb": "https://d-nb.info/" + r.SourceID}
		}
		// no cover: the DNB/MVB cover service is licensed to libraries only (design 09)
		out = append(out, r)
	}
	return out, nil
}

// Lookup by ISBN or EAN (books, CDs and LPs).
func (p DNB) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	code := c.Primary()
	if c.UPC12 != "" && c.ISBN13 == "" {
		code = c.UPC12
	}
	return p.query(ctx, f, "num="+code)
}

// Search by title and person.
func (p DNB) Search(ctx context.Context, f Fetcher, q SearchQuery, _ string) ([]Record, error) {
	var parts []string
	if q.Title != "" {
		parts = append(parts, "tit="+cqlQuote(q.Title))
	}
	if q.Author != "" {
		parts = append(parts, "per="+cqlQuote(q.Author))
	}
	if q.Text != "" && len(parts) == 0 {
		parts = append(parts, "woe="+cqlQuote(q.Text))
	}
	if len(parts) == 0 {
		return nil, nil
	}
	return p.query(ctx, f, strings.Join(parts, " and "))
}

func cqlQuote(s string) string {
	return `"` + strings.NewReplacer(`"`, "", `\`, "").Replace(s) + `"`
}
