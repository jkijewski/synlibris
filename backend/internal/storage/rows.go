package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Row is one table row as plain values, keyed by column name: the shape of
// the open JSON export (EXP-010). Values are string, int64, float64, bool,
// json.RawMessage (JSON text columns) or absent for NULL.
type Row = map[string]any

// Queryer is satisfied by *sql.DB and *sql.Tx.
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Execer is satisfied by *sql.DB and *sql.Tx.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Kinds name columns whose stored form differs from their export form.
type Kinds struct {
	JSON []string // TEXT holding JSON: exported as JSON, not as a string
	Bool []string // INTEGER 0/1: exported as true/false
}

// Rows reads every row of a query. NULL columns are left out, so a row holds
// only the fields that have a value.
func Rows(ctx context.Context, q Queryer, k Kinds, query string, args ...any) ([]Row, error) {
	rs, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := Row{}
		for i, c := range cols {
			v := vals[i]
			if v == nil {
				continue
			}
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			switch {
			case slices.Contains(k.JSON, c):
				s, _ := v.(string)
				if s == "" || !json.Valid([]byte(s)) {
					continue
				}
				v = json.RawMessage(s)
			case slices.Contains(k.Bool, c):
				n, _ := v.(int64)
				v = n != 0
			}
			r[c] = v
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// Insert writes one row with the columns of cols that the row has; the
// statement prefix names the table ("INSERT INTO catalog_item"), so the
// owner of the table is visible in the caller's code (ADR 0005).
func Insert(ctx context.Context, tx Execer, prefix string, cols []string, r Row) error {
	var names []string
	var args []any
	for _, c := range cols {
		v, ok := r[c]
		if !ok || v == nil {
			continue
		}
		a, err := sqlValue(v)
		if err != nil {
			return fmt.Errorf("%s: field %s: %w", prefix, c, err)
		}
		names = append(names, c)
		args = append(args, a)
	}
	if len(names) == 0 {
		return fmt.Errorf("%s: empty row", prefix)
	}
	q := prefix + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(names)), ",") + ")"
	_, err := tx.ExecContext(ctx, q, args...)
	return err
}

// sqlValue turns a decoded JSON value into what SQLite stores.
func sqlValue(v any) (any, error) {
	switch x := v.(type) {
	case string, int64, float64, int:
		return x, nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, nil
		}
		return x.Float64()
	case json.RawMessage:
		return string(x), nil
	default: // objects and arrays are stored as JSON text
		b, err := json.Marshal(x)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	}
}

// Str reads a text field of a row ("" when absent).
func Str(r Row, k string) string {
	s, _ := r[k].(string)
	return s
}
