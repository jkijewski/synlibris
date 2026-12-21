package lookup

import (
	"context"
	"encoding/xml"
	"strconv"
	"strings"
)

// EISBN is the Polish ISBN agency's ONIX feed (e-isbn.pl, no key).
type EISBN struct{}

func (EISBN) Info() Info {
	return Info{Name: "eisbn", Label: "e-ISBN", Hosts: []string{"e-isbn.pl"}, TestCode: "9788381962469", Rank: 20,
		CoverRank: 1, ISBNPrefixes: []string{"97883"}}
}

type onix struct {
	Products []struct {
		RecordReference string `xml:"RecordReference"`
		Descriptive     struct {
			ProductForm string `xml:"ProductForm"`
			Measures    []struct {
				Type  string `xml:"MeasureType"`
				Value string `xml:"Measurement"`
				Unit  string `xml:"MeasureUnitCode"`
			} `xml:"Measure"`
			Titles []struct {
				TitleType string `xml:"TitleType"`
				Elements  []struct {
					PartNumber string `xml:"PartNumber"`
					TitleText  string `xml:"TitleText"`
					Subtitle   string `xml:"Subtitle"`
				} `xml:"TitleElement"`
			} `xml:"TitleDetail"`
			Collections []struct {
				Titles []struct {
					Elements []struct {
						PartNumber string `xml:"PartNumber"`
						TitleText  string `xml:"TitleText"`
					} `xml:"TitleElement"`
				} `xml:"TitleDetail"`
			} `xml:"Collection"`
			Contributors []struct {
				Role         string `xml:"ContributorRole"`
				Name         string `xml:"PersonName"`
				NameInverted string `xml:"PersonNameInverted"`
			} `xml:"Contributor"`
			EditionNumber string `xml:"EditionNumber"`
			Languages     []struct {
				Code string `xml:"LanguageCode"`
			} `xml:"Language"`
			Extents []struct {
				Type  string `xml:"ExtentType"`
				Value string `xml:"ExtentValue"`
			} `xml:"Extent"`
		} `xml:"DescriptiveDetail"`
		Supply []struct {
			Prices []struct {
				Type     string `xml:"PriceType"`
				Amount   string `xml:"PriceAmount"`
				Currency string `xml:"CurrencyCode"`
			} `xml:"Price"`
		} `xml:"ProductSupply>SupplyDetail"`
		Collateral struct {
			Texts []struct {
				Type string `xml:"TextType"`
				Text string `xml:"Text"`
			} `xml:"TextContent"`
			Resources []struct {
				ContentType string   `xml:"ResourceContentType"`
				Links       []string `xml:"ResourceVersion>ResourceLink"`
			} `xml:"SupportingResource"`
		} `xml:"CollateralDetail"`
		Publishing struct {
			Imprint    string `xml:"Imprint>ImprintName"`
			Publishers []struct {
				Name string `xml:"PublisherName"`
			} `xml:"Publisher"`
			City  string `xml:"CityOfPublication"`
			Dates []struct {
				Role string `xml:"PublishingDateRole"`
				Date string `xml:"Date"`
			} `xml:"PublishingDate"`
		} `xml:"PublishingDetail"`
	} `xml:"Product"`
}

// onixBinding names the common ONIX ProductForm codes for books.
var onixBinding = map[string]string{"BB": "hardback", "BC": "paperback", "BE": "spiral", "BH": "board book", "BF": "leaflet"}

var onixRoles = map[string]string{"A01": "author", "B06": "translator", "A12": "illustrator", "B01": "editor", "A13": "photographer"}

func parseEISBN(b []byte) ([]Record, error) {
	var o onix
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	if err := dec.Decode(&o); err != nil {
		return nil, err
	}
	var out []Record
	for _, p := range o.Products {
		d := p.Descriptive
		r := Record{Source: "eisbn", SourceID: p.RecordReference, MediaType: "book", Identifiers: map[string]string{}}
		for _, t := range d.Titles {
			if t.TitleType == "01" && len(t.Elements) > 0 {
				e := t.Elements[0]
				r.Title = strings.TrimSpace(e.TitleText)
				r.Subtitle = strings.TrimSpace(e.Subtitle)
				// "Opowieści niesamowite, t. 5: z języka polskiego" repeats the subtitle
				if r.Subtitle != "" {
					r.Title = strings.TrimSpace(strings.TrimSuffix(r.Title, ": "+r.Subtitle))
				}
			}
		}
		for _, c := range d.Collections {
			for _, t := range c.Titles {
				if len(t.Elements) > 0 && r.Series == "" {
					r.Series, r.SeriesNumber = t.Elements[0].TitleText, t.Elements[0].PartNumber
				}
			}
		}
		for _, c := range d.Contributors {
			n := strings.TrimSpace(c.Name)
			if n == "" {
				n = personName(c.NameInverted)
			}
			if n == "" || strings.EqualFold(n, "praca zbiorowa") {
				continue
			}
			role := onixRoles[c.Role]
			if role == "" {
				role = "author"
			}
			r.People = append(r.People, Person{Name: n, Role: role})
		}
		if d.EditionNumber != "" {
			r.Edition = d.EditionNumber
		}
		r.Binding = onixBinding[d.ProductForm]
		for _, sd := range p.Supply {
			for _, pr := range sd.Prices {
				if r.Price == "" && pr.Amount != "" && (pr.Type == "02" || pr.Type == "04" || pr.Type == "01") {
					r.Price = strings.TrimSpace(pr.Amount + " " + pr.Currency)
				}
			}
		}
		var h, w, unit string
		for _, m := range d.Measures {
			switch m.Type {
			case "01":
				h, unit = m.Value, m.Unit
			case "02":
				w = m.Value
			}
		}
		if h != "" && w != "" {
			r.Dimensions = h + " × " + w + " " + unit
		} else if h != "" {
			r.Dimensions = h + " " + unit
		}
		if len(d.Languages) > 0 {
			r.Language = normLang(d.Languages[0].Code)
		}
		for _, e := range d.Extents {
			if e.Type == "05" || e.Type == "00" || e.Type == "07" {
				r.Pages, _ = strconv.Atoi(e.Value)
			}
		}
		for _, t := range p.Collateral.Texts {
			if (t.Type == "03" || t.Type == "02" || t.Type == "10") && r.Description == "" {
				r.Description = plainText(t.Text)
			}
		}
		for _, res := range p.Collateral.Resources {
			if res.ContentType == "01" {
				r.CoverURLs = append(r.CoverURLs, res.Links...)
			}
		}
		r.Publisher = strings.TrimSpace(p.Publishing.Imprint)
		if r.Publisher == "" && len(p.Publishing.Publishers) > 0 {
			r.Publisher = strings.TrimSpace(p.Publishing.Publishers[0].Name)
		}
		r.Place = p.Publishing.City
		for _, dt := range p.Publishing.Dates {
			if dt.Role == "01" && len(dt.Date) >= 4 {
				r.Year, _ = strconv.Atoi(dt.Date[:4])
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// Lookup asks e-ISBN by the 13-digit ISBN.
func (p EISBN) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	if c.ISBN13 == "" {
		return nil, nil
	}
	st, b, err := f.Get(ctx, p.Info().Name, "https://e-isbn.pl/IsbnWeb/api.xml?isbn="+c.ISBN13, nil)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("e-ISBN", st)
	}
	return parseEISBN(b)
}

// Search is not offered by e-ISBN's API.
