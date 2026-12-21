package lookup

import (
	"context"
	"slices"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// The owner's order of sources (Settings → Sources, up/down arrows,
// LKP-170). Routing still decides which sources a code is asked at (by
// ISBN group, home country); the owner's order decides which of them come
// first: whose data wins when they differ, and the order of search results.
// Without an order set, the routing order applies.

// positions returns the owner's positions by source name; empty when no
// order was set.
func (s *Service) positions(ctx context.Context) map[string]int {
	pos := map[string]int{}
	rs, err := s.DB.R.QueryContext(ctx, `SELECT source, position FROM lookup_source_state WHERE position IS NOT NULL`)
	if err != nil {
		return pos
	}
	defer rs.Close()
	for rs.Next() {
		var n string
		var p int
		if rs.Scan(&n, &p) == nil {
			pos[n] = p
		}
	}
	return pos
}

// Ordered sorts source names by the owner's order (stable: sources the
// owner has not placed, e.g. added by a later version, keep their relative
// order after the placed ones). Without an owner's order it returns names
// unchanged.
func (s *Service) Ordered(ctx context.Context, names []string) []string {
	pos := s.positions(ctx)
	if len(pos) == 0 {
		return names
	}
	out := slices.Clone(names)
	key := func(n string) int {
		if p, ok := pos[n]; ok {
			return p
		}
		return 1 << 20
	}
	slices.SortStableFunc(out, func(a, b string) int { return key(a) - key(b) })
	return out
}

// CustomOrder tells whether the owner has set an order.
func (s *Service) CustomOrder(ctx context.Context) bool { return len(s.positions(ctx)) > 0 }

// SetOrder stores the owner's order: every known source once. An empty list
// goes back to the automatic order (routing only).
func (s *Service) SetOrder(ctx context.Context, names []string) error {
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE lookup_source_state SET position=NULL`); err != nil {
		return err
	}
	if len(names) > 0 {
		if len(names) != len(s.Providers) {
			return platform.Invalid("order_incomplete", "The order must list every source once.")
		}
		seen := map[string]bool{}
		for i, n := range names {
			if s.provider(n) == nil || seen[n] {
				return platform.Invalid("order_incomplete", "The order must list every source once.")
			}
			seen[n] = true
			if _, err := tx.ExecContext(ctx, `INSERT INTO lookup_source_state (source, position) VALUES (?,?)
				ON CONFLICT(source) DO UPDATE SET position=excluded.position`, n, (i+1)*10); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
