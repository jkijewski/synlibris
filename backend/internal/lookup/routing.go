package lookup

import (
	_ "embed"

	"encoding/json"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

//go:embed routing.json
var defaultRouting []byte

// Routing is configuration, not code (LKP-020).
type Routing struct {
	Groups []struct {
		Prefix string   `json:"prefix"`
		Chain  []string `json:"chain"`
	} `json:"groups"`
	// EANGroups route product codes (not ISBN/ISSN) by GS1 country prefix:
	// a book with only a shop EAN is still found in its national catalogue.
	EANGroups []struct {
		Prefix string   `json:"prefix"`
		Chain  []string `json:"chain"`
	} `json:"ean_groups"`
	Countries   []Country `json:"countries"`
	Periodical  []string  `json:"periodical"`
	MusicOrFilm []string  `json:"music_or_film"`
	Search      []string  `json:"search"`
	// SearchMedia: the title search order for music and films (artist and
	// title, film title); the home country's sources that hold the medium
	// follow.
	SearchMedia map[string][]string `json:"search_media"`
	// CatNo: the sources asked for a catalogue number (ADD-140), and after a
	// record or film was found by barcode, to complete it (LKP-030).
	CatNo []string `json:"catalogue_number"`
}

// Country is a choice for "Most of my collection comes from" (LKP-020): its
// national sources are asked first.
type Country struct {
	Code    string   `json:"code"`
	Name    string   `json:"name"`
	Sources []string `json:"sources"`
}

// HomeSources returns the sources of a country code ("" or unknown: none).
func (r Routing) HomeSources(code string) []string {
	for _, c := range r.Countries {
		if c.Code == code {
			return c.Sources
		}
	}
	return nil
}

// SearchChain is the title-search order with the home country's sources
// first; for music and films the media's own order, then the home sources.
func (r Routing) SearchChain(home string, media mediatype.Family) []string {
	if media == "" || media == mediatype.Book {
		return dedupe(append(append([]string{}, r.HomeSources(home)...), r.Search...))
	}
	return dedupe(append(append([]string{}, r.SearchMedia[string(media)]...), r.HomeSources(home)...))
}

// DefaultRouting returns the shipped routing table.
func DefaultRouting() Routing {
	var r Routing
	if err := json.Unmarshal(defaultRouting, &r); err != nil {
		panic(err)
	}
	return r
}

// Chain returns the source order for a code; home is the owner's country
// choice ("" = by registration group only).
func (r Routing) Chain(c Code, home string) []string {
	var chain []string
	switch c.Class {
	case "book":
		best := ""
		for _, g := range r.Groups {
			if strings.HasPrefix(c.ISBN13, g.Prefix) && len(g.Prefix) > len(best) {
				best, chain = g.Prefix, g.Chain
			}
		}
	case "periodical":
		chain = r.Periodical
	default:
		// A product EAN can be a book without an ISBN barcode: after the
		// music/film sources, ask the national catalogue of the code's GS1
		// prefix and the owner's home sources.
		chain = append([]string{}, r.MusicOrFilm...)
		best := ""
		for _, g := range r.EANGroups {
			if strings.HasPrefix(c.EAN13, g.Prefix) && len(g.Prefix) > len(best) {
				best = g.Prefix
				chain = append(append([]string{}, r.MusicOrFilm...), g.Chain...)
			}
		}
		chain = append(chain, r.HomeSources(home)...)
	}
	if c.Class == "book" || c.Class == "periodical" {
		chain = append(append([]string{}, r.HomeSources(home)...), chain...)
	}
	return dedupe(chain)
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
