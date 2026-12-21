package lookup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// OpenLibrary is openlibrary.org (no key; asks for caching and a User-Agent).
type OpenLibrary struct{}

func (OpenLibrary) Info() Info {
	// cover images redirect to archive.org and its numbered mirrors
	return Info{Name: "openlibrary", Label: "Open Library", Hosts: []string{"openlibrary.org", "covers.openlibrary.org", "archive.org", "*.us.archive.org"},
		TestCode: "9780261103573", OpenText: true, CoverRank: 3, Rank: 50}
}

type olName struct {
	Name string `json:"name"`
}

// olBook is one entry of /api/books?jscmd=data: the edition with author
// names resolved, so one request is enough (the /isbn/ endpoint redirects
// and needs one more request per author, which ran past the 5 s limit).
type olBook struct {
	Key           string          `json:"key"`
	Title         string          `json:"title"`
	Subtitle      string          `json:"subtitle"`
	Authors       []olName        `json:"authors"`
	Publishers    []olName        `json:"publishers"`
	PublishPlaces []olName        `json:"publish_places"`
	PublishDate   string          `json:"publish_date"`
	Pages         int             `json:"number_of_pages"`
	Subjects      []olName        `json:"subjects"`
	Notes         json.RawMessage `json:"notes"`
	TOC           []struct {
		Title string `json:"title"`
	} `json:"table_of_contents"`
	Classification struct {
		Dewey []string `json:"dewey_decimal_class"`
	} `json:"classifications"`
	Cover map[string]string `json:"cover"`
}

// Lookup reads the edition in one request (author names included).
func (p OpenLibrary) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	if c.ISBN13 == "" && c.ISBN10 == "" {
		return nil, nil
	}
	isbn := c.ISBN13
	if isbn == "" {
		isbn = c.ISBN10
	}
	st, b, err := f.Get(ctx, p.Info().Name, "https://openlibrary.org/api/books?bibkeys=ISBN:"+isbn+"&jscmd=data&format=json", nil)
	if err != nil {
		return nil, err
	}
	if st == 404 {
		return nil, nil
	}
	if st != 200 {
		return nil, errHTTP("Open Library", st)
	}
	var resp map[string]olBook
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	e, ok := resp["ISBN:"+isbn]
	if !ok || e.Title == "" {
		return nil, nil
	}
	r := Record{Source: p.Info().Name, SourceID: strings.TrimPrefix(e.Key, "/books/"), MediaType: "book", Title: e.Title, Subtitle: e.Subtitle,
		Year: firstYear(e.PublishDate), Pages: e.Pages, Identifiers: map[string]string{}}
	if r.SourceID != "" {
		r.Identifiers["ol_id"] = r.SourceID
		r.Links = map[string]string{"openlibrary": "https://openlibrary.org/books/" + r.SourceID}
	}
	for _, a := range e.Authors {
		if a.Name != "" && len(r.People) < 10 {
			r.People = append(r.People, Person{Name: a.Name, Role: "author"})
		}
	}
	if len(e.Publishers) > 0 {
		r.Publisher = e.Publishers[0].Name
	}
	if len(e.PublishPlaces) > 0 {
		r.Place = e.PublishPlaces[0].Name
	}
	for _, s := range e.Subjects {
		if s.Name != "" && len(r.Subjects) < 10 {
			r.Subjects = append(r.Subjects, s.Name)
		}
	}
	for _, d := range e.Classification.Dewey {
		r.Classification = append(r.Classification, "DDC "+d)
	}
	var note struct {
		Value string `json:"value"`
	}
	var noteS string
	if json.Unmarshal(e.Notes, &note) == nil && note.Value != "" {
		r.Notes = []string{note.Value}
	} else if json.Unmarshal(e.Notes, &noteS) == nil && noteS != "" {
		r.Notes = []string{noteS}
	}
	for _, t := range e.TOC {
		if t.Title != "" && len(r.Contents) < 200 {
			r.Contents = append(r.Contents, t.Title)
		}
	}
	if u := e.Cover["large"]; u != "" {
		r.CoverURLs = []string{u + "?default=false"}
	} else {
		r.CoverURLs = []string{"https://covers.openlibrary.org/b/isbn/" + isbn + "-L.jpg?default=false"}
	}
	return []Record{r}, nil
}

// Search uses search.json.
func (p OpenLibrary) Search(ctx context.Context, f Fetcher, q SearchQuery, _ string) ([]Record, error) {
	v := url.Values{"limit": {"10"}, "fields": {"key,title,subtitle,author_name,first_publish_year,publisher,isbn,language,cover_i"}}
	if q.Title != "" {
		v.Set("title", q.Title)
	}
	if q.Author != "" {
		v.Set("author", q.Author)
	}
	if q.Text != "" {
		v.Set("q", q.Text)
	}
	st, b, err := f.Get(ctx, p.Info().Name, "https://openlibrary.org/search.json?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		return nil, errHTTP("Open Library", st)
	}
	var resp struct {
		Docs []struct {
			Key       string   `json:"key"`
			Title     string   `json:"title"`
			Subtitle  string   `json:"subtitle"`
			Authors   []string `json:"author_name"`
			Year      int      `json:"first_publish_year"`
			Publisher []string `json:"publisher"`
			ISBN      []string `json:"isbn"`
			Language  []string `json:"language"`
			CoverI    int      `json:"cover_i"`
		} `json:"docs"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	var out []Record
	for _, d := range resp.Docs {
		r := Record{Source: p.Info().Name, SourceID: d.Key, MediaType: "book", Title: d.Title, Subtitle: d.Subtitle, Year: d.Year, Identifiers: map[string]string{}}
		for _, a := range d.Authors {
			r.People = append(r.People, Person{Name: a, Role: "author"})
		}
		if len(d.Publisher) > 0 {
			r.Publisher = d.Publisher[0]
		}
		if len(d.Language) > 0 {
			r.Language = normLang(d.Language[0])
		}
		for _, i := range d.ISBN {
			if c, ok := Normalize(i); ok && c.ISBN13 != "" {
				r.Identifiers["isbn13"] = c.ISBN13
				break
			}
		}
		if d.CoverI > 0 {
			r.CoverURLs = []string{fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg?default=false", d.CoverI)}
		}
		out = append(out, r)
	}
	return out, nil
}
