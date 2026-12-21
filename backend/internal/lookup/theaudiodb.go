package lookup

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// TheAudioDB (theaudiodb.com) is a community music database with album
// art per MusicBrainz release group. It adds a cover to a record another
// source found (an enricher). It needs a key (LKP-090): the free key "123"
// works for personal use at 30 requests per minute; supporters get their
// own. The images are uploaded by its users; the rights stay with the rights
// holders: private use (licence class "private", design 09).
type TheAudioDB struct{}

func (TheAudioDB) Info() Info {
	return Info{Name: "theaudiodb", Label: "TheAudioDB", Hosts: []string{"www.theaudiodb.com", "r2.theaudiodb.com", "*.theaudiodb.com"}, NeedsKey: true,
		TestQuery: SearchQuery{Title: "Nevermind", Media: mediatype.Music},
		TestIDs:   map[string]string{"musicbrainz_rg": "1b022e01-4da6-387b-8658-8678046e4cef"},
		Timeout:   8 * time.Second, Media: []mediatype.Family{mediatype.Music}, CoverRank: 3, Rank: 76}
}

func init() { Register(TheAudioDB{}) }

// Enrich adds the album cover of a record (front; the HQ file when there is one).
func (p TheAudioDB) Enrich(ctx context.Context, f Fetcher, m Merged, key string) ([]Record, error) {
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, "/?#&") {
		return nil, platform.Invalid("no_key", "No TheAudioDB key.")
	}
	g, err := MusicBrainzGroup(ctx, f, m.Identifiers)
	if err != nil || g == "" {
		return nil, err
	}
	st, b, err := f.Get(ctx, "theaudiodb", "https://www.theaudiodb.com/api/v1/json/"+url.PathEscape(key)+"/album-mb.php?"+url.Values{"i": {g}}.Encode(),
		map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	if st == 404 {
		return nil, nil
	}
	if st != 200 {
		return nil, errHTTP("TheAudioDB", st)
	}
	var resp struct {
		Album []struct {
			ID      string `json:"idAlbum"`
			Title   string `json:"strAlbum"`
			Thumb   string `json:"strAlbumThumb"`
			ThumbHQ string `json:"strAlbumThumbHQ"`
		} `json:"album"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return nil, err
	}
	if len(resp.Album) == 0 {
		return nil, nil
	}
	a := resp.Album[0]
	var urls []string
	for _, u := range []string{a.ThumbHQ, a.Thumb} {
		if strings.HasPrefix(u, "https://") {
			urls = append(urls, u)
		}
	}
	if len(urls) == 0 {
		return nil, nil
	}
	title := m.Title
	if title == "" {
		title = a.Title
	}
	return []Record{{Source: "theaudiodb", Title: title, CoverURLs: urls,
		Links: map[string]string{"theaudiodb": "https://www.theaudiodb.com/album/" + a.ID}}}, nil
}
