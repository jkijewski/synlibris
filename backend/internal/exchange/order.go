package exchange

import (
	"bytes"
	"encoding/json"
	"sort"

	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Rows are maps, which encoding/json writes in alphabetical order; people
// read the export more easily with the id and title first and the nested
// lists last, so fields are written in this order, then any others
// alphabetically.
var fieldOrder = []string{
	"format", "schema_version", "exported_at", "app_version", "database_schema", "file", "changes", "contents", "family",
	"seq", "changed_at", "entity", "entity_id",
	"id", "role", "user_id", "entry_id", "item_id", "copy_id", "direction", "friend_id", "person_id", "parent_id", "source", "key",
	"name", "name_folded", "media_type", "title", "title_folded", "title_sort", "subtitle", "original_title", "people", "people_folded",
	"publisher", "published_year", "year", "language", "edition", "format_detail", "pages", "runtime", "description",
	"series_name", "series_number", "status", "former_reason", "former_date", "former_to", "former_price", "location_id",
	"condition", "purchase_date", "purchase_price", "current_value", "progress", "finished_on", "rating", "favourite",
	"total", "kind", "value", "position", "field", "provider", "fetched_at",
	"started_on", "due_on", "reminders", "due_soon_days", "last_reminded_at", "returned_at", "returned_by", "return_condition", "closed_reason",
	"priority", "where_seen", "price", "phone", "email", "channel", "note", "notes", "op",
	"entered_by_hand", "never_expose", "cover_path", "cover_source", "cover_source_url", "cover_image_url", "cover_expires_at",
	"cover_checked_at", "cover_sources_tried", "cover_origin_url", "cover_fetched_at", "cover_licence_class", "cover_licence_note", "extra", "record", "old_json", "new_json",
	"version", "created_by", "updated_by", "created_at", "updated_at", "deleted_at", "closed_at", "closed_item_id", "closed_by", "device_id",
	"locations", "series", "items", "friends", "loans", "wishlist", "api_keys",
	"identifiers", "contributors", "copies", "marks", "field_sources", "codes",
}

var rank = func() map[string]int {
	m := map[string]int{}
	for i, k := range fieldOrder {
		if _, dup := m[k]; !dup {
			m[k] = i
		}
	}
	return m
}()

// ordered writes v as compact JSON with object fields in fieldOrder.
func ordered(buf *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case storage.Row:
		return orderedMap(buf, x)
	case []storage.Row:
		buf.WriteByte('[')
		for i, r := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := orderedMap(buf, r); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
		return nil
	case []any:
		buf.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := ordered(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
		return nil
	case json.RawMessage:
		return json.Compact(buf, x)
	case Contents:
		b, err := marshal(x)
		buf.Write(b)
		return err
	}
	b, err := marshal(v)
	if err != nil {
		return err
	}
	// a struct (Library, Contents) goes through its fields in declared order;
	// its Row fields are re-ordered by decoding them as Rows
	if b[0] == '{' {
		var m storage.Row
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		if err := dec.Decode(&m); err == nil {
			return orderedMap(buf, m)
		}
	}
	buf.Write(b)
	return nil
}

func orderedMap(buf *bytes.Buffer, m storage.Row) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, oki := rank[keys[i]]
		rj, okj := rank[keys[j]]
		switch {
		case oki && okj:
			return ri < rj
		case oki != okj:
			return oki
		}
		return keys[i] < keys[j]
	})
	buf.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := marshal(k)
		buf.Write(kb)
		buf.WriteByte(':')
		if err := ordered(buf, m[k]); err != nil {
			return err
		}
	}
	buf.WriteByte('}')
	return nil
}

// marshal is json.Marshal without HTML escaping (titles keep their & and <).
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// encodeOrdered writes v in field order, pretty-printed or as one line.
func encodeOrdered(v any, pretty bool) ([]byte, error) {
	var compact bytes.Buffer
	if err := ordered(&compact, v); err != nil {
		return nil, err
	}
	if !pretty {
		compact.WriteByte('\n')
		return compact.Bytes(), nil
	}
	var out bytes.Buffer
	if err := json.Indent(&out, compact.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}
