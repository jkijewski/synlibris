package lookup

import (
	"context"
	"encoding/xml"
	"net/url"
	"strings"
	"time"
)

// More national and union catalogues (all free ones that need
// no key). Each was checked with one request on 2026-12-05. Most answer SRU
// with MARC 21 XML, so they share one provider type and the MARC parser.

// MARCSRU is a catalogue that answers an ISBN query with MARC 21 XML.
type MARCSRU struct {
	ID, Title string
	Host      string // API host for the allow-list
	URL       string // lookup URL; {isbn} is replaced
	Test      string // a code the catalogue holds
	Rank      int    // default position in the owner's list
	Link      func(m marcRecord) string
}

func (p MARCSRU) Info() Info {
	return Info{Name: p.ID, Label: p.Title, Hosts: []string{p.Host}, TestCode: p.Test, Rank: p.Rank}
}

// Lookup asks by ISBN-13, then ISBN-10.
func (p MARCSRU) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	for _, form := range []string{c.ISBN13, c.ISBN10} {
		if form == "" {
			continue
		}
		st, b, err := f.Get(ctx, p.ID, strings.ReplaceAll(p.URL, "{isbn}", url.QueryEscape(form)), nil)
		if err != nil {
			return nil, err
		}
		if st != 200 {
			return nil, errHTTP(p.Title, st)
		}
		ms, err := parseMARCXML(b)
		if err != nil {
			return nil, err
		}
		var out []Record
		for _, m := range ms {
			r := m.toRecord(p.ID)
			r.SourceID = m.Control["001"]
			if p.Link != nil {
				if l := p.Link(m); l != "" {
					r.Links = map[string]string{p.ID: l}
				}
			}
			out = append(out, r)
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return nil, nil
}

// Search is not offered: these catalogues are asked by code only.

func alma(id, title, host, path, test string, rank int) MARCSRU {
	return MARCSRU{ID: id, Title: title, Host: host, Test: test, Rank: rank,
		URL: "https://" + host + "/view/sru/" + path + "?version=1.2&operation=searchRetrieve&recordSchema=marcxml&maximumRecords=5&query=alma.isbn={isbn}"}
}

// LoC is the Library of Congress (US).
var LoC = MARCSRU{ID: "loc", Title: "Library of Congress", Host: "lx2.loc.gov", Test: "9780547928227", Rank: 70,
	URL: "https://lx2.loc.gov/sru/lcdb?version=1.1&operation=searchRetrieve&recordSchema=marcxml&maximumRecords=5&query=bath.isbn={isbn}",
	Link: func(m marcRecord) string {
		if f, ok := m.first("010"); ok {
			if n := strings.TrimSpace(f.sub("a")); n != "" {
				return "https://lccn.loc.gov/" + strings.ReplaceAll(n, " ", "")
			}
		}
		return ""
	}}

// LIBRIS is the Swedish union catalogue (National Library of Sweden).
var LIBRIS = MARCSRU{ID: "libris", Title: "LIBRIS (Sweden)", Host: "libris.kb.se", Test: "9780261103573", Rank: 120,
	URL: "https://libris.kb.se/xsearch?query=isbn:{isbn}&format=marcxml&n=5",
	Link: func(m marcRecord) string {
		if id := m.Control["001"]; id != "" {
			return "https://libris.kb.se/bib/" + id
		}
		return ""
	}}

// Alma-based national and union catalogues.
var (
	BNE    = alma("bne", "Biblioteca Nacional de España", "catalogo.bne.es", "34BNE_INST", "9788479607760", 80)
	Oria   = alma("oria", "Oria (Norwegian libraries)", "bibsys.alma.exlibrisgroup.com", "47BIBSYS_NETWORK", "9780007440818", 90)
	OBV    = alma("obv", "Austrian libraries (ÖNB, OBV)", "obv-at-obvsg.alma.exlibrisgroup.com", "43ACC_NETWORK", "9783257229530", 100)
	Swissc = alma("swisscovery", "swisscovery (Swiss libraries)", "swisscovery.slsp.ch", "41SLSP_NETWORK", "9783257229530", 110)
)

func init() {
	for _, p := range []Provider{LoC, BNE, Oria, OBV, Swissc, LIBRIS, NDL{}} {
		Register(p)
	}
}

// NDL is the National Diet Library, Japan (OpenSearch, RSS with DC-NDL).
type NDL struct{}

func (NDL) Info() Info {
	// answers take about 6 s
	return Info{Name: "ndl", Label: "National Diet Library (Japan)", Hosts: []string{"ndlsearch.ndl.go.jp"}, TestCode: "9784101010014",
		Timeout: 12 * time.Second, Rank: 130}
}

func (p NDL) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	if c.ISBN13 == "" {
		return nil, nil
	}
	st, b, err := f.Get(ctx, p.Info().Name, "https://ndlsearch.ndl.go.jp/api/opensearch?cnt=5&isbn="+c.ISBN13, nil)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("NDL", st)
	}
	return parseNDL(b)
}

func parseNDL(b []byte) ([]Record, error) {
	type ident struct {
		Type  string `xml:"type,attr"`
		Value string `xml:",chardata"`
	}
	var rss struct {
		Items []struct {
			Link        string   `xml:"link"`
			Title       string   `xml:"http://purl.org/dc/elements/1.1/ title"`
			Creators    []string `xml:"http://purl.org/dc/elements/1.1/ creator"`
			Publisher   string   `xml:"http://purl.org/dc/elements/1.1/ publisher"`
			Date        string   `xml:"http://purl.org/dc/elements/1.1/ date"`
			Edition     string   `xml:"http://ndl.go.jp/dcndl/terms/ edition"`
			Extent      string   `xml:"http://purl.org/dc/terms/ extent"`
			Series      string   `xml:"http://ndl.go.jp/dcndl/terms/ seriesTitle"`
			Identifiers []ident  `xml:"http://purl.org/dc/elements/1.1/ identifier"`
			Subjects    []ident  `xml:"http://purl.org/dc/elements/1.1/ subject"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(b, &rss); err != nil {
		return nil, err
	}
	var out []Record
	for _, it := range rss.Items {
		r := Record{Source: "ndl", MediaType: "book", Title: strings.TrimSpace(it.Title), Publisher: it.Publisher, Year: firstYear(it.Date),
			Edition: it.Edition, Series: it.Series, Language: "ja", Pages: firstPages(it.Extent), Identifiers: map[string]string{}}
		if r.Title == "" {
			continue
		}
		for _, c := range it.Creators {
			// Japanese names keep family name first: "夏目, 漱石" -> "夏目 漱石"
			if n := strings.TrimSpace(strings.ReplaceAll(trimPunct(reDates.ReplaceAllString(c, "")), ",", "")); n != "" {
				r.People = append(r.People, Person{Name: n, Role: "author"})
			}
		}
		for _, id := range it.Identifiers {
			if strings.HasSuffix(id.Type, ":ISBN13") || strings.HasSuffix(id.Type, ":ISBN") {
				if cd, ok := Normalize(id.Value); ok && cd.ISBN13 != "" {
					r.Identifiers["isbn13"] = cd.ISBN13
				}
			}
		}
		for _, s := range it.Subjects {
			if strings.HasSuffix(s.Type, ":NDC9") || strings.HasSuffix(s.Type, ":NDC10") {
				r.Classification = append(r.Classification, "NDC "+s.Value)
			}
		}
		if strings.HasPrefix(it.Link, "https://ndlsearch.ndl.go.jp/") {
			r.Links = map[string]string{"ndl": it.Link}
		}
		out = append(out, r)
	}
	return out, nil
}
