package catalog

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Facts the wishlist module needs (WISH-040, WISH-050).

// CopyAddedHook is told, inside the catalogue's transaction, that a copy
// joined the library (status "in library"; borrowed copies do not count).
type CopyAddedHook func(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, itemID string) error

// CodeForms returns the comparable forms of product codes: ISBN-13, EAN and
// UPC as digits, and an ISBN-10 also as its ISBN-13, so the same edition
// matches however it was written. Other kinds of code are left out.
func CodeForms(ids []Identifier) []string {
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, i := range ids {
		v := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(i.Value)))
		switch i.Kind {
		case "isbn13", "ean", "upc":
			if allDigits(v) && (len(v) == 13 || len(v) == 12) {
				add(v)
			}
		case "isbn10":
			if len(v) == 10 && allDigits(v[:9]) {
				add(isbn10To13(v))
			}
		}
	}
	return out
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func isbn10To13(d string) string {
	s := "978" + d[:9]
	sum := 0
	for i, c := range s {
		n := int(c - '0')
		if i%2 == 1 {
			n *= 3
		}
		sum += n
	}
	return s + string(rune('0'+(10-sum%10)%10))
}

// MatchKeys are what identifies an item for the wishlist: its codes, folded
// title and folded people.
type MatchKeys struct {
	Codes  []string
	Title  string // folded
	People []string
}

// MatchKeysTx reads an item's match keys inside the caller's transaction.
func (s *Service) MatchKeysTx(ctx context.Context, tx *sql.Tx, itemID string) (MatchKeys, error) {
	var k MatchKeys
	if err := tx.QueryRowContext(ctx, `SELECT title FROM catalog_item WHERE id=?`, itemID).Scan(&k.Title); err != nil {
		return k, err
	}
	k.Title = platform.Fold(k.Title)
	rows, err := tx.QueryContext(ctx, `SELECT kind, value FROM catalog_identifier WHERE item_id=?`, itemID)
	if err != nil {
		return k, err
	}
	var ids []Identifier
	for rows.Next() {
		var i Identifier
		if err := rows.Scan(&i.Kind, &i.Value); err != nil {
			rows.Close()
			return k, err
		}
		ids = append(ids, i)
	}
	rows.Close()
	k.Codes = CodeForms(ids)
	prow, err := tx.QueryContext(ctx, `SELECT p.name_folded FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id WHERE c.item_id=? ORDER BY c.position`, itemID)
	if err != nil {
		return k, err
	}
	defer prow.Close()
	for prow.Next() {
		var n string
		if err := prow.Scan(&n); err != nil {
			return k, err
		}
		k.People = append(k.People, n)
	}
	return k, prow.Err()
}

// MatchKeys reads an item's match keys.
func (s *Service) MatchKeys(ctx context.Context, itemID string) (MatchKeys, error) {
	tx, err := s.DB.R.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return MatchKeys{}, err
	}
	defer tx.Rollback()
	return s.MatchKeysTx(ctx, tx, itemID)
}

// HaveCodes returns which of the codes belong to a live item the family has
// (a copy in the library or lent out), for "now in the library" (WISH-050).
func (s *Service) HaveCodes(ctx context.Context, codes []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(codes) == 0 {
		return out, nil
	}
	rows, err := s.DB.R.QueryContext(ctx, `SELECT kind, value, item_id FROM catalog_identifier WHERE kind IN ('isbn13','isbn10','ean','upc')
		AND item_id IN (SELECT i.id FROM catalog_item i JOIN catalog_copy c ON c.item_id=i.id
			WHERE i.deleted_at IS NULL AND c.deleted_at IS NULL AND c.status IN ('in_library','lent_out'))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	want := map[string]bool{}
	for _, c := range codes {
		want[c] = true
	}
	for rows.Next() {
		var i Identifier
		var item string
		if err := rows.Scan(&i.Kind, &i.Value, &item); err != nil {
			return nil, err
		}
		for _, f := range CodeForms([]Identifier{i}) {
			if want[f] {
				out[f] = true
			}
		}
	}
	return out, rows.Err()
}
