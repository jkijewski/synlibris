package lookup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// MusicBrainz is musicbrainz.org (core data CC0, no key). It asks for one
// request a second and a User-Agent with a contact (the NAS sends the
// project's address), and answers 503 when busy, which pauses it (LKP-080).
// Its releases link the Cover Art Archive, whose images (rights holders',
// private use) are fetched through this source's limits.
type MusicBrainz struct{}

func (MusicBrainz) Info() Info {
	return Info{Name: "musicbrainz", Label: "MusicBrainz", Hosts: []string{"musicbrainz.org", "coverartarchive.org"},
		SharedHosts: []string{"archive.org", "*.archive.org"},
		TestCode:    "5099902894225", Timeout: 8 * time.Second, Media: []mediatype.Family{mediatype.Music}, CoverRank: 2, Rank: 25}
}

func init() { Register(MusicBrainz{}) }

// mbInc: what a full release lookup includes (the release group for the
// album art of fanart.tv and TheAudioDB).
const mbInc = "recordings artist-credits labels genres release-groups"

type mbRelease struct {
	ID           string `json:"id"`
	ReleaseGroup *struct {
		ID string `json:"id"`
	} `json:"release-group"`
	Title        string `json:"title"`
	Date         string `json:"date"`
	Country      string `json:"country"`
	Barcode      string `json:"barcode"`
	Score        int    `json:"score"`
	ArtistCredit []struct {
		Name       string `json:"name"`
		JoinPhrase string `json:"joinphrase"`
	} `json:"artist-credit"`
	LabelInfo []struct {
		CatalogNumber string `json:"catalog-number"`
		Label         *struct {
			Name string `json:"name"`
		} `json:"label"`
	} `json:"label-info"`
	Media []struct {
		Position   int    `json:"position"`
		Format     string `json:"format"`
		TrackCount int    `json:"track-count"`
		Tracks     []struct {
			Number       string `json:"number"`
			Title        string `json:"title"`
			Length       int    `json:"length"` // ms
			ArtistCredit []struct {
				Name       string `json:"name"`
				JoinPhrase string `json:"joinphrase"`
			} `json:"artist-credit"`
		} `json:"tracks"`
	} `json:"media"`
	CoverArt struct {
		Front bool `json:"front"`
	} `json:"cover-art-archive"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
}

func (p MusicBrainz) get(ctx context.Context, f Fetcher, path string, v url.Values) ([]byte, error) {
	v.Set("fmt", "json")
	st, b, err := f.Get(ctx, "musicbrainz", "https://musicbrainz.org/ws/2/"+path+"?"+v.Encode(), map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	switch st {
	case 200:
		return b, nil
	case 404:
		return nil, nil
	}
	return nil, errHTTP("MusicBrainz", st)
}

// query searches releases (Lucene syntax) and completes the best one.
func (p MusicBrainz) query(ctx context.Context, f Fetcher, q string) ([]Record, error) {
	b, err := p.get(ctx, f, "release", url.Values{"query": {q}, "limit": {"8"}})
	if err != nil || b == nil {
		return nil, err
	}
	var resp struct {
		Releases []mbRelease `json:"releases"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	var rs []mbRelease
	for _, r := range resp.Releases {
		if r.Score >= 70 { // the search also returns loose matches
			rs = append(rs, r)
		}
	}
	if len(rs) == 0 {
		return nil, nil
	}
	var out []Record
	full, err := p.get(ctx, f, "release/"+rs[0].ID, url.Values{"inc": {mbInc}})
	if err != nil {
		return nil, err
	}
	if full != nil {
		var d mbRelease
		if err := json.Unmarshal(full, &d); err != nil {
			return nil, err
		}
		out = append(out, mbRecord(d))
	} else {
		out = append(out, mbRecord(rs[0]))
	}
	for _, r := range rs[1:] {
		out = append(out, mbRecord(r))
	}
	return out, nil
}

// luceneQuote quotes a value for a MusicBrainz search.
func luceneQuote(s string) string {
	return `"` + strings.NewReplacer(`"`, "", `\`, "").Replace(s) + `"`
}

// Lookup by barcode (EAN or UPC).
func (p MusicBrainz) Lookup(ctx context.Context, f Fetcher, c Code, _ string) ([]Record, error) {
	if c.EAN13 == "" || c.ISBN13 != "" || c.ISSN != "" {
		return nil, nil
	}
	code := c.EAN13
	if c.UPC12 != "" {
		code = c.UPC12 + " OR barcode:" + c.EAN13
	}
	return p.query(ctx, f, "barcode:"+code)
}

// LookupCatNo by the label's catalogue number (ADD-140).
func (p MusicBrainz) LookupCatNo(ctx context.Context, f Fetcher, catno, _ string) ([]Record, error) {
	vs := CatNoVariants(catno)
	var parts []string
	for _, v := range vs {
		parts = append(parts, "catno:"+luceneQuote(v))
	}
	return p.query(ctx, f, strings.Join(parts, " OR "))
}

// Search by artist (Author) and title.
func (p MusicBrainz) Search(ctx context.Context, f Fetcher, q SearchQuery, _ string) ([]Record, error) {
	var parts []string
	if q.Title != "" {
		parts = append(parts, "release:"+luceneQuote(q.Title))
	}
	if q.Author != "" {
		parts = append(parts, "artist:"+luceneQuote(q.Author))
	}
	if q.Text != "" && len(parts) == 0 {
		parts = append(parts, luceneQuote(q.Text))
	}
	if len(parts) == 0 {
		return nil, nil
	}
	return p.query(ctx, f, strings.Join(parts, " AND "))
}

func mbCredit(cs []struct {
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
}) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteString(c.Name + c.JoinPhrase)
	}
	return strings.TrimSpace(b.String())
}

// mbMedia maps a MusicBrainz medium format to a media type.
func mbMedia(format string) string {
	f := strings.ToLower(format)
	switch {
	case strings.Contains(f, "vinyl"), strings.Contains(f, "shellac"), strings.Contains(f, "flexi"):
		return "vinyl"
	case strings.Contains(f, "cassette"):
		return "cassette"
	case strings.Contains(f, "blu-ray"):
		return "bluray"
	case strings.Contains(f, "dvd-video"):
		return "dvd"
	case f == "vhs":
		return "vhs"
	case strings.Contains(f, "vcd"):
		return "vcd"
	}
	return "cd"
}

func mbRecord(d mbRelease) Record {
	r := Record{Source: "musicbrainz", SourceID: d.ID, Title: d.Title, Year: firstYear(d.Date), Country: d.Country,
		Identifiers: map[string]string{"musicbrainz_id": d.ID},
		Links:       map[string]string{"musicbrainz": "https://musicbrainz.org/release/" + d.ID}}
	if d.ReleaseGroup != nil {
		r.group = d.ReleaseGroup.ID
	}
	for _, a := range d.ArtistCredit {
		if a.Name != "" && a.Name != "Various Artists" {
			r.People = append(r.People, Person{Name: a.Name, Role: "artist"})
		}
	}
	for _, l := range d.LabelInfo {
		if r.Publisher == "" && l.Label != nil {
			r.Publisher = l.Label.Name
		}
		if r.Identifiers["catalogue_no"] == "" && l.CatalogNumber != "" && !strings.EqualFold(l.CatalogNumber, "[none]") {
			r.Identifiers["catalogue_no"] = l.CatalogNumber
		}
	}
	if c, ok := Normalize(d.Barcode); ok && c.EAN13 != "" && c.ISBN13 == "" {
		r.Identifiers["ean"] = c.EAN13
	}
	var formats []string
	count := map[string]int{}
	for i, m := range d.Media {
		if i == 0 {
			r.MediaType = mbMedia(m.Format)
		}
		if count[m.Format] == 0 {
			formats = append(formats, m.Format)
		}
		count[m.Format]++
		for _, t := range m.Tracks {
			tr := Track{Disc: m.Position, Position: t.Number, Title: t.Title}
			if t.Length > 0 {
				s := (t.Length + 500) / 1000
				tr.Length = fmt.Sprintf("%d:%02d", s/60, s%60)
			}
			if a := mbCredit(t.ArtistCredit); a != "" && a != mbCredit(d.ArtistCredit) {
				tr.Artist = a
			}
			if len(r.Tracks) < 300 {
				r.Tracks = append(r.Tracks, tr)
			}
		}
	}
	for i, f := range formats {
		if count[f] > 1 {
			formats[i] = fmt.Sprintf("%d × %s", count[f], f)
		}
	}
	r.Format = strings.Join(formats, " + ")
	if len(count) > 1 {
		r.MediaType = "box" // e.g. CD + DVD under one code (CAT-110)
	}
	for _, g := range d.Genres {
		if len(r.Genres) < 10 {
			r.Genres = append(r.Genres, g.Name)
		}
	}
	if d.CoverArt.Front {
		r.CoverURLs = []string{"https://coverartarchive.org/release/" + d.ID + "/front-500"}
	}
	return r
}

// MusicBrainzGroup returns the MusicBrainz release group (the album, across
// its editions) of a record or film candidate: from its MusicBrainz release
// id, else by its barcode at MusicBrainz. fanart.tv and TheAudioDB keep
// album art per release group. The requests go through MusicBrainz's own
// limits and cache (the release lookup is the one Lookup already made).
func MusicBrainzGroup(ctx context.Context, f Fetcher, ids map[string]string) (string, error) {
	p := MusicBrainz{}
	if g := ids["musicbrainz_rg"]; reMBID.MatchString(g) {
		return g, nil // given (Test connection)
	}
	if id := ids["musicbrainz_id"]; id != "" && reMBID.MatchString(id) {
		b, err := p.get(ctx, f, "release/"+id, url.Values{"inc": {mbInc}})
		if err != nil || b == nil {
			return "", err
		}
		var d mbRelease
		if err := json.Unmarshal(b, &d); err != nil {
			return "", err
		}
		if d.ReleaseGroup != nil {
			return d.ReleaseGroup.ID, nil
		}
		return "", nil
	}
	c, ok := Normalize(ids["ean"])
	if !ok {
		c, ok = Normalize(ids["upc"])
	}
	if !ok || c.EAN13 == "" {
		return "", nil
	}
	recs, err := p.Lookup(ctx, f, c, "")
	if err != nil || len(recs) == 0 {
		return "", err
	}
	return recs[0].group, nil
}

var reMBID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
