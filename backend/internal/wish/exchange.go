package wish

import (
	"context"
	"database/sql"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Everyone's wishlist in the open export (the owner's export
// includes the wishlists), the import into an empty library and
// "Clear all data" (EXP-010, EXP-120, EXP-130).

var entryColumns = []string{"id", "user_id", "media_type", "title", "title_folded", "people", "people_folded", "publisher", "year", "edition", "format",
	"record", "priority", "note", "where_seen", "price", "cover_path", "cover_source", "cover_origin_url", "cover_fetched_at", "cover_licence_class", "cover_licence_note",
	"created_at", "updated_at", "version", "closed_at", "closed_reason", "closed_item_id", "closed_by"}

// DumpTx reads every wishlist entry, open and closed, with its codes.
func (s *Service) DumpTx(ctx context.Context, q storage.Queryer) ([]storage.Row, error) {
	es, err := storage.Rows(ctx, q, storage.Kinds{JSON: []string{"record"}}, `SELECT id, user_id, media_type, title, title_folded, people, people_folded,
		publisher, year, edition, format, record, priority, note, where_seen, price, cover_path, cover_source, cover_origin_url, cover_fetched_at, cover_licence_class, cover_licence_note,
		created_at, updated_at, version, closed_at, closed_reason, closed_item_id, closed_by FROM wish_entry ORDER BY user_id, created_at, id`)
	if err != nil {
		return nil, err
	}
	codes, err := storage.Rows(ctx, q, storage.Kinds{}, `SELECT entry_id, code FROM wish_code ORDER BY entry_id, code`)
	if err != nil {
		return nil, err
	}
	by := map[string][]string{}
	for _, c := range codes {
		by[storage.Str(c, "entry_id")] = append(by[storage.Str(c, "entry_id")], storage.Str(c, "code"))
	}
	for _, e := range es {
		cs := by[storage.Str(e, "id")]
		if cs == nil {
			cs = []string{}
		}
		e["codes"] = cs
	}
	return es, nil
}

// CountTx counts the entries (an import needs none).
func (s *Service) CountTx(ctx context.Context, tx *sql.Tx) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM wish_entry`).Scan(&n)
	return n, err
}

// LoadTx writes the entries and their codes, keeping their ids.
func (s *Service) LoadTx(ctx context.Context, tx *sql.Tx, es []storage.Row, user func(string) string) error {
	for _, e := range es {
		for _, k := range []string{"user_id", "closed_by"} {
			if v := storage.Str(e, k); v != "" {
				e[k] = user(v)
			}
		}
		if storage.Str(e, "title_folded") == "" {
			e["title_folded"] = platform.Fold(storage.Str(e, "title"))
		}
		if _, ok := e["record"]; !ok {
			e["record"] = "{}"
		}
		if err := storage.Insert(ctx, tx, "INSERT INTO wish_entry", entryColumns, e); err != nil {
			return err
		}
		codes, _ := e["codes"].([]any)
		for _, c := range codes {
			if v, ok := c.(string); ok && v != "" {
				if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO wish_code (entry_id, code) VALUES (?,?)`, storage.Str(e, "id"), v); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ClearTx deletes every wishlist entry. Wish covers stay as files.
func (s *Service) ClearTx(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM wish_code`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM wish_entry`)
	return err
}
