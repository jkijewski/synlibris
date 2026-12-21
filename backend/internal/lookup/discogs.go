package lookup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// Discogs is api.discogs.com: the best coverage of records, Polish and
// PRL-era pressings included (design 09). It needs the owner's personal
// access token (Discogs → Settings → Developers → Generate new token), allows
// 60 requests a minute, and its terms allow showing data at most 6 hours
// old, with "Data provided by Discogs" wherever it appears; images are kept
// only as a cache and never shared (LKP-130, LKP-150).
type Discogs struct{}

func (Discogs) Info() Info {
	return Info{Name: "discogs", Label: "Discogs", Hosts: []string{"api.discogs.com", "i.discogs.com"}, NeedsKey: true,
		TestCode: "5099902894225", Timeout: 12 * time.Second, CacheTTL: 6 * time.Hour, Media: []mediatype.Family{mediatype.Music},
		CoverRank: 1, Rank: 15, Attribution: "Data provided by Discogs. SynLibris is not affiliated with Discogs."}
}

func init() { Register(Discogs{}) }

// discogsKeep: search results returned besides the best one, as other editions.
const discogsKeep = 8

type discogsResult struct {
	ID         int64    `json:"id"`
	Title      string   `json:"title"` // "Artist - Title"
	Year       string   `json:"year"`
	Country    string   `json:"country"`
	Format     []string `json:"format"`
	Label      []string `json:"label"`
	CatNo      string   `json:"catno"`
	Barcode    []string `json:"barcode"`
	Genre      []string `json:"genre"`
	Style      []string `json:"style"`
	CoverImage string   `json:"cover_image"`
	URI        string   `json:"uri"`
	Type       string   `json:"type"`
}

type discogsRelease struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Year    int    `json:"year"`
	Country string `json:"country"`
	URI     string `json:"uri"`
	Notes   string `json:"notes"`
	Artists []struct {
		Name string `json:"name"`
		ANV  string `json:"anv"`
		Join string `json:"join"`
	} `json:"artists"`
	Labels []struct {
		Name  string `json:"name"`
		CatNo string `json:"catno"`
	} `json:"labels"`
	Formats []struct {
		Name         string   `json:"name"`
		Qty          string   `json:"qty"`
		Descriptions []string `json:"descriptions"`
		Text         string   `json:"text"`
	} `json:"formats"`
	Genres      []string       `json:"genres"`
	Styles      []string       `json:"styles"`
	Tracklist   []discogsTrack `json:"tracklist"`
	Identifiers []struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"identifiers"`
	Images []struct {
		Type string `json:"type"`
		URI  string `json:"uri"`
	} `json:"images"`
}

type discogsTrack struct {
	Position  string         `json:"position"`
	Type      string         `json:"type_"`
	Title     string         `json:"title"`
	Duration  string         `json:"duration"`
	SubTracks []discogsTrack `json:"sub_tracks"`
	Artists   []struct {
		Name string `json:"name"`
		Join string `json:"join"`
	} `json:"artists"`
}

var reDiscogsNum = regexp.MustCompile(`\s\(\d+\)$`) // "Kult (2)" → "Kult"

func discogsName(s string) string {
	return strings.TrimSpace(reDiscogsNum.ReplaceAllString(strings.TrimSpace(s), ""))
}

// discogsMedia maps a Discogs format name to a media type.
func discogsMedia(name string) string {
	switch strings.ToLower(name) {
	case "box set":
		return "box"
	case "vinyl", "lathe cut", "flexi-disc", "shellac", "acetate":
		return "vinyl"
	case "cassette", "microcassette", "dcc":
		return "cassette"
	case "dvd", "dvdr", "dvd-video":
		return "dvd"
	case "blu-ray", "blu-ray-r":
		return "bluray"
	case "vhs", "betamax", "video8":
		return "vhs"
	case "vcd", "svcd":
		return "vcd"
	}
	return "cd" // CD, CDr, SACD, Hybrid, File (rare in a home collection)
}

func (p Discogs) get(ctx context.Context, f Fetcher, path string, v url.Values, key string) ([]byte, error) {
	u := "https://api.discogs.com" + path
	if v != nil {
		u += "?" + v.Encode()
	}
	st, b, err := f.Get(ctx, "discogs", u, map[string]string{"Authorization": "Discogs token=" + key})
	if err != nil {
		return nil, err
	}
	switch st {
	case 200:
		return b, nil
	case 404:
		return nil, nil
	}
	return nil, errHTTP("Discogs", st)
}

// search runs one database search for releases.
func (p Discogs) search(ctx context.Context, f Fetcher, v url.Values, key string) ([]discogsResult, error) {
	v.Set("type", "release")
	v.Set("per_page", strconv.Itoa(discogsKeep+1))
	b, err := p.get(ctx, f, "/database/search", v, key)
	if err != nil || b == nil {
		return nil, err
	}
	var resp struct {
		Results []discogsResult `json:"results"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	return resp.Results, nil
}

// records turns search results into records: the first with the full
// release (tracklist, notes, images), the others from the search answer.
func (p Discogs) records(ctx context.Context, f Fetcher, rs []discogsResult, key string) ([]Record, error) {
	if len(rs) == 0 {
		return nil, nil
	}
	var out []Record
	b, err := p.get(ctx, f, fmt.Sprintf("/releases/%d", rs[0].ID), nil, key)
	if err != nil {
		return nil, err
	}
	if b != nil {
		r, err := parseDiscogsRelease(b)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	} else {
		out = append(out, discogsSummary(rs[0]))
	}
	for _, r := range rs[1:] {
		out = append(out, discogsSummary(r))
	}
	return out, nil
}

// Lookup by barcode, then by the barcode as free text: Discogs' barcode
// index misses some releases that carry the code (design 09).
func (p Discogs) Lookup(ctx context.Context, f Fetcher, c Code, key string) ([]Record, error) {
	if c.EAN13 == "" || c.ISBN13 != "" || c.ISSN != "" {
		return nil, nil
	}
	code := c.EAN13
	if c.UPC12 != "" {
		code = c.UPC12
	}
	rs, err := p.search(ctx, f, url.Values{"barcode": {code}}, key)
	if err == nil && len(rs) == 0 {
		rs, err = p.search(ctx, f, url.Values{"q": {code}}, key)
	}
	if err != nil {
		return nil, err
	}
	return p.records(ctx, f, rs, key)
}

// Survey lists releases whose barcode starts with a company prefix
// (ADD-190): one search, the summaries only (format and label).
func (p Discogs) Survey(ctx context.Context, f Fetcher, prefix, key string) ([]Record, error) {
	v := url.Values{"barcode": {prefix}, "type": {"release"}, "per_page": {"25"}}
	b, err := p.get(ctx, f, "/database/search", v, key)
	if err != nil || b == nil {
		return nil, err
	}
	var resp struct {
		Results []discogsResult `json:"results"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	var out []Record
	for _, r := range resp.Results {
		// the barcode index matches inside codes too: keep only codes that
		// start with the prefix
		if !slices.ContainsFunc(r.Barcode, func(b string) bool { return strings.HasPrefix(digitsOnly(b), prefix) }) {
			continue
		}
		out = append(out, discogsSummary(r))
	}
	return out, nil
}

// LookupCatNo by the label's catalogue number (ADD-140).
func (p Discogs) LookupCatNo(ctx context.Context, f Fetcher, catno, key string) ([]Record, error) {
	for i, v := range CatNoVariants(catno) {
		if i == 2 { // each spelling costs a request of the 60 a minute
			break
		}
		rs, err := p.search(ctx, f, url.Values{"catno": {v}}, key)
		if err != nil {
			return nil, err
		}
		if len(rs) > 0 {
			return p.records(ctx, f, rs, key)
		}
	}
	return nil, nil
}

// Search by artist (Author) and title.
func (p Discogs) Search(ctx context.Context, f Fetcher, q SearchQuery, key string) ([]Record, error) {
	v := url.Values{}
	if q.Title != "" {
		v.Set("release_title", q.Title)
	}
	if q.Author != "" {
		v.Set("artist", q.Author)
	}
	if q.Text != "" {
		v.Set("q", q.Text)
	}
	if q.Year > 0 {
		v.Set("year", strconv.Itoa(q.Year))
	}
	if len(v) == 0 {
		return nil, nil
	}
	rs, err := p.search(ctx, f, v, key)
	if err != nil {
		return nil, err
	}
	return p.records(ctx, f, rs, key)
}

func discogsSummary(r discogsResult) Record {
	rec := Record{Source: "discogs", SourceID: strconv.FormatInt(r.ID, 10), Identifiers: map[string]string{"discogs_id": strconv.FormatInt(r.ID, 10)}}
	artist, title, ok := strings.Cut(r.Title, " - ")
	if !ok {
		title, artist = r.Title, ""
	}
	rec.Title = strings.TrimSpace(title)
	for a := range strings.SplitSeq(artist, ", ") { // several artists are joined in the title
		if a = discogsName(a); a != "" && a != "Various" {
			rec.People = append(rec.People, Person{Name: a, Role: "artist"})
		}
	}
	rec.Year, _ = strconv.Atoi(r.Year)
	rec.Country = r.Country
	if len(r.Format) > 0 {
		rec.MediaType = discogsMedia(r.Format[0])
		rec.Format = strings.Join(r.Format, ", ")
	}
	if len(r.Label) > 0 {
		rec.Publisher = discogsName(r.Label[0])
	}
	if r.CatNo != "" && !strings.EqualFold(r.CatNo, "none") {
		rec.Identifiers["catalogue_no"] = r.CatNo
	}
	for _, b := range r.Barcode {
		if c, ok := Normalize(b); ok && c.EAN13 != "" && c.ISBN13 == "" {
			rec.Identifiers["ean"] = c.EAN13
			break
		}
	}
	rec.Genres = append(append([]string{}, r.Genre...), r.Style...)
	if r.CoverImage != "" && !strings.Contains(r.CoverImage, "spacer.gif") {
		rec.CoverURLs = []string{r.CoverImage}
	}
	if r.URI != "" {
		rec.Links = map[string]string{"discogs": "https://www.discogs.com" + r.URI}
	}
	return rec
}

var reDiscogsDisc = regexp.MustCompile(`^(?:CD|DVD|LP|Disc)?\s*(\d+)[-.](\d+[a-z]?)$`)

func parseDiscogsRelease(b []byte) (Record, error) {
	var d discogsRelease
	if err := json.Unmarshal(b, &d); err != nil {
		return Record{}, err
	}
	id := strconv.FormatInt(d.ID, 10)
	r := Record{Source: "discogs", SourceID: id, Title: strings.TrimSpace(d.Title), Year: d.Year, Country: d.Country,
		Identifiers: map[string]string{"discogs_id": id}}
	for _, a := range d.Artists {
		n := a.ANV
		if n == "" {
			n = a.Name
		}
		if n = discogsName(n); n != "" && n != "Various" {
			r.People = append(r.People, Person{Name: n, Role: "artist"})
		}
	}
	if len(d.Labels) > 0 {
		r.Publisher = discogsName(d.Labels[0].Name)
		if c := strings.TrimSpace(d.Labels[0].CatNo); c != "" && !strings.EqualFold(c, "none") {
			r.Identifiers["catalogue_no"] = c
		}
	}
	var formats []string
	discs := 0
	for i, fm := range d.Formats {
		qty, _ := strconv.Atoi(fm.Qty)
		if qty < 1 {
			qty = 1
		}
		if i == 0 {
			r.MediaType = discogsMedia(fm.Name)
		}
		if !strings.EqualFold(fm.Name, "box set") {
			discs += qty
		}
		s := fm.Name
		if qty > 1 {
			s = fmt.Sprintf("%d × %s", qty, fm.Name)
		}
		if len(fm.Descriptions) > 0 {
			s += ", " + strings.Join(fm.Descriptions, ", ")
		}
		if fm.Text != "" {
			s += " (" + fm.Text + ")"
		}
		formats = append(formats, s)
	}
	// a set of several discs or formats under one code is a box (CAT-110)
	if discs > 1 && (len(d.Formats) > 1 || r.MediaType == "box") {
		r.MediaType = "box"
	}
	r.Format = strings.Join(formats, " + ")
	r.Genres = append(append([]string{}, d.Genres...), d.Styles...)
	if n := strings.TrimSpace(d.Notes); n != "" {
		if len(n) > 2000 {
			n = n[:2000] + "…"
		}
		r.Notes = []string{n}
	}
	r.Tracks = discogsTracks(d.Tracklist)
	for _, id := range d.Identifiers {
		if id.Type != "Barcode" {
			continue
		}
		if c, ok := Normalize(id.Value); ok && c.EAN13 != "" && c.ISBN13 == "" {
			r.Identifiers["ean"] = c.EAN13
			break
		}
	}
	for _, im := range d.Images { // primary image first
		if im.Type == "primary" && im.URI != "" {
			r.CoverURLs = append([]string{im.URI}, r.CoverURLs...)
		} else if im.URI != "" && len(r.CoverURLs) < 2 {
			r.CoverURLs = append(r.CoverURLs, im.URI)
		}
	}
	if d.URI != "" {
		r.Links = map[string]string{"discogs": d.URI}
	}
	return r, nil
}

// discogsTracks reads the tracklist: headings are skipped, index tracks
// give their sub-tracks, "1-3" and "CD2-3" positions give the disc.
func discogsTracks(ts []discogsTrack) []Track {
	var out []Track
	for _, t := range ts {
		switch t.Type {
		case "heading":
			continue
		case "index":
			if len(t.SubTracks) > 0 {
				out = append(out, discogsTracks(t.SubTracks)...)
				continue
			}
		}
		tr := Track{Disc: 1, Position: t.Position, Title: strings.TrimSpace(t.Title), Length: t.Duration}
		if m := reDiscogsDisc.FindStringSubmatch(t.Position); m != nil {
			tr.Disc, _ = strconv.Atoi(m[1])
			tr.Position = m[2]
		}
		var names []string
		for _, a := range t.Artists {
			names = append(names, discogsName(a.Name))
		}
		tr.Artist = strings.Join(names, ", ")
		if tr.Title != "" && len(out) < 300 {
			out = append(out, tr)
		}
	}
	return out
}
