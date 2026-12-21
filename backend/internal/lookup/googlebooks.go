package lookup

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

// GoogleBooks needs the owner's API key (the keyless quota is always used up).
type GoogleBooks struct{}

func (GoogleBooks) Info() Info {
	return Info{Name: "googlebooks", Label: "Google Books", Hosts: []string{"www.googleapis.com", "books.google.com"}, NeedsKey: true,
		TestCode: "9780261103573", DailyLimit: 800, OpenText: true, CoverRank: 2, Rank: 60,
		Attribution: "Powered by Google Books."}
}

// googleLarge: a search answer links only a small preview of the cover
// (128 px wide). Google's image server sends the biggest picture it has up
// to the width asked for with fife=w<width> (seen: 300-1200 px), so that
// address goes first and the preview stays as the fallback.
func googleLarge(u string) []string {
	if !strings.Contains(u, "books.google.") || !strings.Contains(u, "/books/content") || strings.Contains(u, "fife=") {
		return []string{u}
	}
	return []string{u + "&fife=w1200", u}
}

func parseGoogle(b []byte) ([]Record, error) {
	var resp struct {
		Items []struct {
			ID   string `json:"id"`
			Info struct {
				Title         string   `json:"title"`
				Subtitle      string   `json:"subtitle"`
				Authors       []string `json:"authors"`
				Publisher     string   `json:"publisher"`
				PublishedDate string   `json:"publishedDate"`
				Description   string   `json:"description"`
				PageCount     int      `json:"pageCount"`
				Language      string   `json:"language"`
				Categories    []string `json:"categories"`
				Identifiers   []struct {
					Type string `json:"type"`
					ID   string `json:"identifier"`
				} `json:"industryIdentifiers"`
				Images map[string]string `json:"imageLinks"`
			} `json:"volumeInfo"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	var out []Record
	for _, it := range resp.Items {
		i := it.Info
		r := Record{Source: "googlebooks", SourceID: it.ID, MediaType: "book", Title: i.Title, Subtitle: i.Subtitle, Publisher: i.Publisher,
			Year: firstYear(i.PublishedDate), Description: plainText(i.Description), Pages: i.PageCount, Language: normLang(i.Language),
			Subjects: i.Categories, Identifiers: map[string]string{"gb_id": it.ID},
			Links: map[string]string{"googlebooks": "https://books.google.com/books?id=" + url.QueryEscape(it.ID)}}
		for _, a := range i.Authors {
			r.People = append(r.People, Person{Name: a, Role: "author"})
		}
		for _, id := range i.Identifiers {
			if id.Type == "ISBN_13" {
				r.Identifiers["isbn13"] = id.ID
			}
		}
		for _, size := range []string{"extraLarge", "large", "medium", "thumbnail"} {
			if u := i.Images[size]; u != "" {
				u = strings.Replace(u, "http://", "https://", 1)
				u = strings.Replace(u, "&edge=curl", "", 1)
				r.CoverURLs = append(r.CoverURLs, googleLarge(u)...)
				break
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func (p GoogleBooks) get(ctx context.Context, f Fetcher, q, key string) ([]Record, error) {
	if key == "" {
		return nil, nil
	}
	v := url.Values{"q": {q}, "maxResults": {"10"}, "key": {key}}
	st, b, err := f.Get(ctx, p.Info().Name, "https://www.googleapis.com/books/v1/volumes?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("Google Books", st)
	}
	return parseGoogle(b)
}

// Lookup by ISBN.
func (p GoogleBooks) Lookup(ctx context.Context, f Fetcher, c Code, key string) ([]Record, error) {
	if c.ISBN13 == "" {
		return nil, nil
	}
	return p.get(ctx, f, "isbn:"+c.ISBN13, key)
}

// Search by title and author.
func (p GoogleBooks) Search(ctx context.Context, f Fetcher, q SearchQuery, key string) ([]Record, error) {
	var parts []string
	if q.Title != "" {
		parts = append(parts, "intitle:"+q.Title)
	}
	if q.Author != "" {
		parts = append(parts, "inauthor:"+q.Author)
	}
	if q.Text != "" {
		parts = append(parts, q.Text)
	}
	if len(parts) == 0 {
		return nil, nil
	}
	return p.get(ctx, f, strings.Join(parts, " "), key)
}

func init() {
	Register(BN{})
	Register(EISBN{})
	Register(DNB{})
	Register(BnF{})
	Register(OpenLibrary{})
	Register(GoogleBooks{})
}
