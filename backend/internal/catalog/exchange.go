package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/search"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// This file is the catalogue's part of the open export, the import of an
// export into an empty library, and "Clear all data" (EXP-010, EXP-120,
// EXP-130). The rows keep the stored column names, so the JSON schema and the
// database say the same thing.

// Columns of each table, in the order the export writes them.
var (
	itemColumns = []string{"id", "media_type", "title", "title_sort", "subtitle", "original_title", "publisher", "published_year", "language", "edition",
		"format_detail", "pages", "runtime", "description", "notes", "series_name", "series_number", "extra", "entered_by_hand", "never_expose",
		"cover_path", "cover_source", "cover_source_url", "cover_image_url", "cover_expires_at", "cover_checked_at", "cover_sources_tried",
		"cover_origin_url", "cover_fetched_at", "cover_licence_class", "cover_licence_note",
		"version", "created_by", "updated_by", "created_at", "updated_at", "deleted_at"}
	copyColumns = []string{"id", "item_id", "status", "former_reason", "former_date", "former_to", "former_price", "location_id", "condition",
		"purchase_date", "purchase_price", "current_value", "notes", "version", "created_by", "created_at", "updated_at", "deleted_at"}
	personColumns      = []string{"id", "name", "name_folded"}
	locationColumns    = []string{"id", "parent_id", "name", "name_folded", "created_at"}
	seriesColumns      = []string{"name_folded", "name", "total", "updated_at"}
	identifierColumns  = []string{"item_id", "kind", "value"}
	contributorColumns = []string{"item_id", "person_id", "role", "position"}
	sourceColumns      = []string{"item_id", "field", "provider", "fetched_at"}
	markColumns        = []string{"item_id", "user_id", "status", "progress", "finished_on", "note", "rating", "favourite", "updated_at"}
	itemKinds          = storage.Kinds{JSON: []string{"extra", "cover_sources_tried"}, Bool: []string{"entered_by_hand", "never_expose"}}
	markKinds          = storage.Kinds{Bool: []string{"favourite"}}
)

// Dump is the whole catalogue: items with their codes, people, copies,
// field sources and everyone's marks nested, plus the people and location
// lists they refer to. Deleted items are included (they can be restored).
type Dump struct {
	People    []storage.Row `json:"people"`
	Locations []storage.Row `json:"locations"`
	Series    []storage.Row `json:"series"` // series with a known number of volumes (CAT-100)
	Items     []storage.Row `json:"items"`
}

// DumpTx reads the catalogue inside the caller's read transaction, so the
// export is one consistent moment.
func (s *Service) DumpTx(ctx context.Context, q storage.Queryer) (*Dump, error) {
	d := &Dump{}
	var err error
	if d.People, err = storage.Rows(ctx, q, storage.Kinds{}, `SELECT id, name, name_folded FROM catalog_person ORDER BY name_folded, id`); err != nil {
		return nil, err
	}
	if d.Locations, err = storage.Rows(ctx, q, storage.Kinds{}, `SELECT id, parent_id, name, created_at FROM catalog_location ORDER BY created_at, id`); err != nil {
		return nil, err
	}
	if d.Series, err = storage.Rows(ctx, q, storage.Kinds{}, `SELECT name, total, updated_at FROM catalog_series ORDER BY name_folded`); err != nil {
		return nil, err
	}
	if d.Items, err = storage.Rows(ctx, q, itemKinds, `SELECT id, media_type, title, title_sort, subtitle, original_title, publisher, published_year, language, edition,
		format_detail, pages, runtime, description, notes, series_name, series_number, extra, entered_by_hand, never_expose,
		cover_path, cover_source, cover_source_url, cover_image_url, cover_expires_at, cover_checked_at, cover_sources_tried,
		cover_origin_url, cover_fetched_at, cover_licence_class, cover_licence_note,
		version, created_by, updated_by, created_at, updated_at, deleted_at FROM catalog_item ORDER BY title_sort, id`); err != nil {
		return nil, err
	}
	byItem := map[string]storage.Row{}
	for _, it := range d.Items {
		byItem[storage.Str(it, "id")] = it
		for _, k := range []string{"identifiers", "contributors", "copies", "marks", "field_sources"} {
			it[k] = []storage.Row{}
		}
	}
	nest := func(key, query string, k storage.Kinds) error {
		rows, err := storage.Rows(ctx, q, k, query)
		if err != nil {
			return err
		}
		for _, r := range rows {
			it := byItem[storage.Str(r, "item_id")]
			if it == nil {
				continue
			}
			delete(r, "item_id")
			it[key] = append(it[key].([]storage.Row), r)
		}
		return nil
	}
	steps := []struct {
		key, query string
		k          storage.Kinds
	}{
		{"identifiers", `SELECT item_id, kind, value FROM catalog_identifier ORDER BY item_id, kind, value`, storage.Kinds{}},
		{"contributors", `SELECT c.item_id, c.person_id, p.name, c.role, c.position FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id ORDER BY c.item_id, c.position`, storage.Kinds{}},
		{"copies", `SELECT id, item_id, status, former_reason, former_date, former_to, former_price, location_id, condition,
			purchase_date, purchase_price, current_value, notes, version, created_by, created_at, updated_at, deleted_at FROM catalog_copy ORDER BY item_id, created_at, id`, storage.Kinds{}},
		{"marks", `SELECT item_id, user_id, status, progress, finished_on, note, rating, favourite, updated_at FROM reading_mark ORDER BY item_id, user_id`, markKinds},
		{"field_sources", `SELECT item_id, field, provider, fetched_at FROM catalog_field_source ORDER BY item_id, field`, storage.Kinds{}},
	}
	for _, st := range steps {
		if err := nest(st.key, st.query, st.k); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// IsEmptyTx tells whether the catalogue holds no item at all, deleted ones
// included: an export is only imported into an empty library (EXP-120).
func (s *Service) IsEmptyTx(ctx context.Context, tx *sql.Tx) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM catalog_item) + (SELECT COUNT(*) FROM catalog_location) + (SELECT COUNT(*) FROM catalog_person) + (SELECT COUNT(*) FROM catalog_series)`).Scan(&n)
	return n == 0, err
}

// LoadTx writes a dump into an empty catalogue, keeping every id, and
// rebuilds the search index. user maps the export's account ids to this
// NAS's ones.
func (s *Service) LoadTx(ctx context.Context, tx *sql.Tx, d *Dump, user func(string) string) error {
	for _, p := range d.People {
		if storage.Str(p, "name_folded") == "" {
			p["name_folded"] = platform.Fold(storage.Str(p, "name"))
		}
		if err := storage.Insert(ctx, tx, "INSERT INTO catalog_person", personColumns, p); err != nil {
			return err
		}
	}
	// parents before children
	done := map[string]bool{}
	for left := d.Locations; len(left) > 0; {
		var next []storage.Row
		for _, l := range left {
			if p := storage.Str(l, "parent_id"); p != "" && !done[p] {
				next = append(next, l)
				continue
			}
			l["name_folded"] = foldLabel(storage.Str(l, "name"))
			if err := storage.Insert(ctx, tx, "INSERT INTO catalog_location", locationColumns, l); err != nil {
				return err
			}
			done[storage.Str(l, "id")] = true
		}
		if len(next) == len(left) {
			return platform.Invalid("bad_locations", "The export's locations refer to a parent location that is not in it.")
		}
		left = next
	}
	for _, sr := range d.Series {
		name := strings.Join(strings.Fields(storage.Str(sr, "name")), " ")
		if name == "" {
			continue
		}
		sr["name"], sr["name_folded"] = name, foldLabel(name)
		if storage.Str(sr, "updated_at") == "" {
			sr["updated_at"] = storage.Now(s.Clock.Now())
		}
		if err := storage.Insert(ctx, tx, "INSERT OR REPLACE INTO catalog_series", seriesColumns, sr); err != nil {
			return err
		}
	}
	mapUsers := func(r storage.Row, keys ...string) {
		for _, k := range keys {
			if v := storage.Str(r, k); v != "" {
				r[k] = user(v)
			}
		}
	}
	for _, it := range d.Items {
		id := storage.Str(it, "id")
		if !platform.ValidID(id) || storage.Str(it, "title") == "" || storage.Str(it, "media_type") == "" {
			return platform.Invalid("bad_item", fmt.Sprintf("An item of the export has no valid id, title or media type (%q).", id))
		}
		it["title_sort"] = platform.SortKey(storage.Str(it, "title"))
		if _, ok := it["extra"]; !ok {
			it["extra"] = "{}"
		}
		mapUsers(it, "created_by", "updated_by")
		if err := storage.Insert(ctx, tx, "INSERT INTO catalog_item", itemColumns, it); err != nil {
			return err
		}
		nested := func(key, prefix string, cols []string, users ...string) error {
			list, _ := it[key].([]any)
			for _, x := range list {
				r, ok := x.(map[string]any)
				if !ok {
					return platform.Invalid("bad_item", "An item of the export has a malformed "+key+" list.")
				}
				r["item_id"] = id
				mapUsers(r, users...)
				if err := storage.Insert(ctx, tx, prefix, cols, r); err != nil {
					return err
				}
			}
			return nil
		}
		if err := nested("identifiers", "INSERT INTO catalog_identifier", identifierColumns); err != nil {
			return err
		}
		if err := nested("contributors", "INSERT INTO catalog_contributor", contributorColumns); err != nil {
			return err
		}
		if err := nested("copies", "INSERT INTO catalog_copy", copyColumns, "created_by"); err != nil {
			return err
		}
		if err := nested("marks", "INSERT INTO reading_mark", markColumns, "user_id"); err != nil {
			return err
		}
		if err := nested("field_sources", "INSERT INTO catalog_field_source", sourceColumns); err != nil {
			return err
		}
		if err := reindex(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// ClearTx deletes the whole catalogue and its search index ("Clear all
// data", EXP-130). Cover files stay in the shared folder: an export refers
// to them by name, so importing it again finds them.
func (s *Service) ClearTx(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`DELETE FROM reading_mark`,
		`DELETE FROM catalog_field_source`,
		`DELETE FROM catalog_contributor`,
		`DELETE FROM catalog_identifier`,
		`DELETE FROM catalog_copy`,
		`DELETE FROM catalog_item`,
		`DELETE FROM catalog_person`,
		`DELETE FROM catalog_location`,
		`DELETE FROM catalog_series`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return search.Clear(ctx, tx)
}
