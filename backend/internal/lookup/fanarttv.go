package lookup

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// FanartTV (fanart.tv) is community artwork for music and films: album
// covers by MusicBrainz release group, film posters by TMDB id. It adds a
// cover to a record or film another source found (an enricher; asked after
// TMDB, whose id it needs for films). It needs the owner's free API key
// (fanart.tv account → API key, LKP-090). The images are uploaded by its
// users; the rights stay with the rights holders: private use (licence
// class "private", design 09). No request limit is published; SynLibris
// asks at most once a second.
type FanartTV struct{}

func (FanartTV) Info() Info {
	return Info{Name: "fanarttv", Label: "fanart.tv", Hosts: []string{"webservice.fanart.tv", "assets.fanart.tv"}, NeedsKey: true,
		TestQuery: SearchQuery{Title: "Nevermind", Media: mediatype.Music},
		TestIDs:   map[string]string{"musicbrainz_rg": "1b022e01-4da6-387b-8658-8678046e4cef"},
		Timeout:   8 * time.Second, Media: []mediatype.Family{mediatype.Music, mediatype.Film}, CoverRank: 4, Rank: 75}
}

func init() { Register(FanartTV{}) }

// Late: films need the TMDB id that TMDB adds in the first round.
func (FanartTV) Late() {}

type fanartImage struct {
	URL   string `json:"url"`
	Lang  string `json:"lang"`
	Likes string `json:"likes"`
}

func (p FanartTV) get(ctx context.Context, f Fetcher, path, key string) ([]byte, error) {
	if key == "" {
		return nil, platform.Invalid("no_key", "No fanart.tv key.")
	}
	st, b, err := f.Get(ctx, "fanarttv", "https://webservice.fanart.tv/v3/"+path+"?"+url.Values{"api_key": {key}}.Encode(), map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	switch st {
	case 200:
		return b, nil
	case 404:
		return nil, nil
	}
	return nil, errHTTP("fanart.tv", st)
}

// Enrich adds the album cover of a record or the poster of a film.
func (p FanartTV) Enrich(ctx context.Context, f Fetcher, m Merged, key string) ([]Record, error) {
	var imgs []fanartImage
	var link string
	switch m.Family() {
	case mediatype.Film:
		id := m.Identifiers["tmdb_id"]
		if id == "" || strings.Trim(id, "0123456789") != "" {
			return nil, nil
		}
		b, err := p.get(ctx, f, "movies/"+id, key)
		if err != nil || b == nil {
			return nil, err
		}
		var resp struct {
			Posters []fanartImage `json:"movieposter"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return nil, err
		}
		imgs, link = resp.Posters, "https://fanart.tv/movie/"+id+"/"
	default: // music, and Test connection
		g, err := MusicBrainzGroup(ctx, f, m.Identifiers)
		if err != nil || g == "" {
			return nil, err
		}
		b, err := p.get(ctx, f, "music/albums/"+g, key)
		if err != nil || b == nil {
			return nil, err
		}
		var resp struct {
			Albums map[string]struct {
				Covers []fanartImage `json:"albumcover"`
			} `json:"albums"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return nil, err
		}
		imgs, link = resp.Albums[g].Covers, "https://fanart.tv/?s="+g
	}
	urls := fanartBest(imgs, m.Language)
	if len(urls) == 0 {
		return nil, nil
	}
	return []Record{{Source: "fanarttv", Title: m.Title, CoverURLs: urls, Links: map[string]string{"fanarttv": link}}}, nil
}

// fanartBest orders images: the item's language first, then English or no
// language, then the rest; within each, the most liked first (at most 2).
func fanartBest(imgs []fanartImage, lang string) []string {
	rank := func(i fanartImage) int {
		switch {
		case lang != "" && i.Lang == lang:
			return 0
		case i.Lang == "en" || i.Lang == "" || i.Lang == "00":
			return 1
		}
		return 2
	}
	likes := func(i fanartImage) int {
		n := 0
		for _, r := range i.Likes {
			if r >= '0' && r <= '9' {
				n = n*10 + int(r-'0')
			}
		}
		return n
	}
	imgs = slices.Clone(imgs)
	slices.SortStableFunc(imgs, func(a, b fanartImage) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return likes(b) - likes(a)
	})
	var out []string
	for _, i := range imgs {
		u := strings.Replace(i.URL, "http://", "https://", 1)
		if strings.HasPrefix(u, "https://assets.fanart.tv/") && len(out) < 2 {
			out = append(out, u)
		}
	}
	return out
}
