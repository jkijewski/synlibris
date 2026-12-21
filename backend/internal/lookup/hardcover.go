package lookup

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Hardcover (hardcover.app) is a community book catalogue with a GraphQL
// API: mostly English-language editions, with covers uploaded by its users.
// It needs the owner's free token (hardcover.app → Settings → API, LKP-090);
// tokens expire and may be reset while the API is in beta, so Test
// connection says when a new one is needed. Free plan: 60 requests per
// minute and 5,000 a day; SynLibris keeps to 1 per second and the daily
// budget below. Its terms forbid training language models on the data and
// using other people's reading data; SynLibris only reads edition records
// and covers. The covers carry no licence of their own: private use
// (licence class "private", design 09).
type Hardcover struct{}

// HardcoverAPI is the GraphQL endpoint.
const HardcoverAPI = "https://api.hardcover.app/v1/graphql"

func (Hardcover) Info() Info {
	return Info{Name: "hardcover", Label: "Hardcover", Hosts: []string{"api.hardcover.app", "assets.hardcover.app", "*.hardcover.app"},
		NeedsKey: true, TestCode: "9780261103573", DailyLimit: 1000, Timeout: 8 * time.Second, CoverRank: 4, Rank: 70}
}

func init() { Register(Hardcover{}) }

const hardcoverQuery = `query Edition($isbn13: String!, $isbn10: String!) {
  editions(where: {_or: [{isbn_13: {_eq: $isbn13}}, {isbn_10: {_eq: $isbn10}}]}, limit: 3) {
    id title subtitle pages release_date isbn_13 isbn_10
    image { url }
    publisher { name }
    book { slug title }
  }
}`

type hcImage struct {
	URL string `json:"url"`
}

type hcEdition struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	Subtitle    string   `json:"subtitle"`
	Pages       int      `json:"pages"`
	ReleaseDate string   `json:"release_date"`
	ISBN13      string   `json:"isbn_13"`
	ISBN10      string   `json:"isbn_10"`
	Image       *hcImage `json:"image"`
	Publisher   *struct {
		Name string `json:"name"`
	} `json:"publisher"`
	Book *struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
	} `json:"book"`
}

// hardcoverAuth: the token as Hardcover shows it ("Bearer eyJ…") or without
// the word Bearer.
func hardcoverAuth(key string) string {
	key = strings.TrimSpace(key)
	if len(key) > 7 && strings.EqualFold(key[:7], "bearer ") {
		key = strings.TrimSpace(key[7:])
	}
	return "Bearer " + key
}

// Lookup finds an edition by ISBN.
func (p Hardcover) Lookup(ctx context.Context, f Fetcher, c Code, key string) ([]Record, error) {
	if c.ISBN13 == "" {
		return nil, nil
	}
	if key == "" {
		return nil, platform.Invalid("no_key", "No Hardcover token.")
	}
	pf, ok := f.(Poster)
	if !ok {
		return nil, platform.Invalid("no_post", "This fetcher cannot ask Hardcover.")
	}
	body, _ := json.Marshal(map[string]any{"query": hardcoverQuery, "variables": map[string]string{"isbn13": c.ISBN13, "isbn10": c.ISBN10}})
	st, b, err := pf.Post(ctx, "hardcover", HardcoverAPI, map[string]string{"Content-Type": "application/json", "Accept": "application/json",
		"Authorization": hardcoverAuth(key)}, body)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("Hardcover", st)
	}
	return parseHardcover(b)
}

func parseHardcover(b []byte) ([]Record, error) {
	var resp struct {
		Data struct {
			Editions []hcEdition `json:"editions"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, errHTTP("Hardcover", 401) // "invalid token" answers come as 200 with an error
	}
	if len(resp.Errors) > 0 {
		return nil, platform.Invalid("hardcover", "Hardcover: "+resp.Errors[0].Message)
	}
	var out []Record
	for _, e := range resp.Data.Editions {
		r := Record{Source: "hardcover", SourceID: jsonInt(e.ID), MediaType: "book", Title: e.Title, Subtitle: e.Subtitle, Pages: e.Pages,
			Year: firstYear(e.ReleaseDate), Identifiers: map[string]string{}, Links: map[string]string{}}
		if c, ok := Normalize(e.ISBN13); ok && c.ISBN13 != "" {
			r.Identifiers["isbn13"] = c.ISBN13
		} else if c, ok := Normalize(e.ISBN10); ok && c.ISBN13 != "" {
			r.Identifiers["isbn13"] = c.ISBN13
		}
		if e.Publisher != nil {
			r.Publisher = e.Publisher.Name
		}
		if e.Book != nil {
			if r.Title == "" {
				r.Title = e.Book.Title
			}
			if e.Book.Slug != "" {
				r.Links["hardcover"] = "https://hardcover.app/books/" + e.Book.Slug
			}
		}
		// only the edition's own cover: the book's cover may show another
		// edition (another language, another publisher)
		if e.Image != nil && e.Image.URL != "" {
			r.CoverURLs = append(r.CoverURLs, e.Image.URL)
		}
		out = append(out, r)
	}
	return out, nil
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
