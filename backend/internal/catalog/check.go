package catalog

import (
	"context"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Owned is one family item found by "Check in library" (ADD-170).
type Owned struct {
	Ownership
	Match     string   `json:"match"` // edition (same code), title (same title, maybe another edition)
	People    string   `json:"people,omitempty"`
	Year      int      `json:"published_year,omitempty"`
	Publisher string   `json:"publisher,omitempty"`
	Codes     []string `json:"codes"`
}

// Check answers "do we have it?" for a scanned or searched book (ADD-170):
// items with one of the codes (the same edition), then items whose title is
// the given title (other editions), each with what the family holds. Items
// the family neither has nor had are left out.
func (s *Service) Check(ctx context.Context, a identity.Actor, codes []string, title string) ([]Owned, error) {
	out := []Owned{}
	seen := map[string]bool{}
	add := func(id, match string) error {
		if seen[id] {
			return nil
		}
		seen[id] = true
		it, err := s.Get(ctx, a, id)
		if err != nil {
			return nil // not visible to this user
		}
		if it.DeletedAt != "" {
			return nil
		}
		o := ownershipOf(a, it.ID, it.Title, it.Copies)
		if o == nil {
			return nil
		}
		ow := Owned{Ownership: *o, Match: match, Year: it.PublishedYear, Publisher: it.Publisher, Codes: []string{}}
		var people []string
		for _, c := range it.Contributors {
			if c.Role == "author" || c.Role == "artist" || c.Role == "director" {
				people = append(people, c.Name)
			}
		}
		ow.People = strings.Join(people, ", ")
		for _, x := range it.Identifiers {
			ow.Codes = append(ow.Codes, x.Value)
		}
		out = append(out, ow)
		return nil
	}
	if len(codes) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")
		args := make([]any, len(codes))
		for i, c := range codes {
			args[i] = c
		}
		rows, err := s.DB.R.QueryContext(ctx, `SELECT DISTINCT x.item_id FROM catalog_identifier x JOIN catalog_item i ON i.id=x.item_id
			WHERE x.value IN (`+ph+`) AND i.deleted_at IS NULL ORDER BY i.created_at LIMIT 20`, args...)
		if err != nil {
			return nil, err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			if err := add(id, "edition"); err != nil {
				return nil, err
			}
		}
	}
	if want := platform.Fold(strings.TrimSpace(title)); want != "" {
		res, err := s.List(ctx, a, ListQuery{Q: title, Status: "all", Limit: 30})
		if err != nil {
			return nil, err
		}
		for _, it := range res.Items {
			if sameTitle(platform.Fold(it.Title), want) {
				if err := add(it.ID, "title"); err != nil {
					return nil, err
				}
			}
		}
	}
	return out, nil
}

// sameTitle: one title is the other, or the other followed by punctuation
// ("Lalka" and "Lalka. T. 1", "Solaris : powieść"), ignoring punctuation and
// case; "Solaris and other stories" is another book.
func sameTitle(a, b string) bool {
	if words(a) == "" || words(b) == "" {
		return false
	}
	if words(a) == words(b) {
		return true
	}
	return volumeOf(a, b) || volumeOf(b, a)
}

// volumeOf: long begins with short's words, then punctuation.
func volumeOf(long, short string) bool {
	w := words(short)
	// walk long word by word until the short title is consumed
	rest := strings.TrimLeftFunc(long, notWord)
	for x := range strings.FieldsSeq(w) {
		if !strings.HasPrefix(rest, x) {
			return false
		}
		rest = rest[len(x):]
		if len(rest) > 0 && !notWord(rune(rest[0])) {
			return false // the word goes on
		}
		if x != strings.Fields(w)[len(strings.Fields(w))-1] {
			rest = strings.TrimLeftFunc(rest, notWord)
		}
	}
	rest = strings.TrimLeft(rest, " ")
	return rest != "" && notWord(rune(rest[0]))
}

func words(s string) string { return strings.Join(strings.FieldsFunc(s, notWord), " ") }

func notWord(r rune) bool {
	return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127)
}
