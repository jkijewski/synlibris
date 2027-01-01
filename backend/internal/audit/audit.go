// Package audit records who changed what, in the same transaction as the
// change (FAM-040), and reads it back as item history and activity feed.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Execer is satisfied by *sql.Tx.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Record writes one change. old and new are maps of changed fields (or nil).
func Record(ctx context.Context, tx Execer, at time.Time, a identity.Actor, entity, entityID, itemID, op string, old, new any) error {
	var oj, nj any
	if old != nil {
		b, _ := json.Marshal(old)
		oj = string(b)
	}
	if new != nil {
		b, _ := json.Marshal(new)
		nj = string(b)
	}
	var dev any
	if a.DeviceID != "" {
		dev = a.DeviceID
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_change (entity, entity_id, item_id, op, old_json, new_json, changed_at, user_id, device_id) VALUES (?,?,?,?,?,?,?,?,?)`,
		entity, entityID, itemID, op, oj, nj, storage.Now(at), nullIf(a.UserID), dev)
	return err
}

func nullIf(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Entry is one history line.
type Entry struct {
	Seq       int64           `json:"seq"`
	Entity    string          `json:"entity"`
	EntityID  string          `json:"entity_id"`
	ItemID    string          `json:"item_id,omitempty"`
	Op        string          `json:"op"`
	Old       json.RawMessage `json:"old,omitempty"`
	New       json.RawMessage `json:"new,omitempty"`
	ChangedAt string          `json:"changed_at"`
	UserID    string          `json:"user_id,omitempty"`
	UserName  string          `json:"user_name,omitempty"`
	Device    string          `json:"device,omitempty"`
}

// ForItem lists the history of one item, newest first.
func ForItem(ctx context.Context, db *sql.DB, itemID string, limit int) ([]Entry, error) {
	return query(ctx, db, `WHERE c.item_id=? ORDER BY c.seq DESC LIMIT ?`, itemID, limit)
}

// Recent lists the latest changes of the whole family (activity feed).
func Recent(ctx context.Context, db *sql.DB, limit int) ([]Entry, error) {
	return query(ctx, db, `ORDER BY c.seq DESC LIMIT ?`, limit)
}

// Get returns one entry.
func Get(ctx context.Context, db *sql.DB, seq int64) (*Entry, error) {
	es, err := query(ctx, db, `WHERE c.seq=?`, seq)
	if err != nil || len(es) == 0 {
		return nil, err
	}
	return &es[0], nil
}

func query(ctx context.Context, db *sql.DB, where string, args ...any) ([]Entry, error) {
	rows, err := db.QueryContext(ctx, `SELECT c.seq, c.entity, c.entity_id, COALESCE(c.item_id,''), c.op, COALESCE(c.old_json,''), COALESCE(c.new_json,''), c.changed_at,
		COALESCE(c.user_id,''), COALESCE(u.name,''), COALESCE(d.name,'') FROM audit_change c
		LEFT JOIN identity_user u ON u.id=c.user_id LEFT JOIN identity_device d ON d.id=c.device_id `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var o, n string
		if err := rows.Scan(&e.Seq, &e.Entity, &e.EntityID, &e.ItemID, &e.Op, &o, &n, &e.ChangedAt, &e.UserID, &e.UserName, &e.Device); err != nil {
			return nil, err
		}
		if o != "" {
			e.Old = json.RawMessage(o)
		}
		if n != "" {
			e.New = json.RawMessage(n)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- open export, import into an empty library, "Clear all data"
// (EXP-010, EXP-120, EXP-130)

var changeColumns = []string{"seq", "entity", "entity_id", "item_id", "op", "old_json", "new_json", "changed_at", "user_id", "device_id"}

var changeKinds = storage.Kinds{JSON: []string{"old_json", "new_json"}}

// Each calls fn with every change, oldest first, inside the caller's read
// transaction (history.ndjson: one change per line). It reads in pages so a
// long history never sits in memory at once.
func Each(ctx context.Context, q storage.Queryer, fn func(storage.Row) error) error {
	var after int64
	for {
		rows, err := storage.Rows(ctx, q, changeKinds, `SELECT seq, entity, entity_id, item_id, op, old_json, new_json, changed_at, user_id, device_id
			FROM audit_change WHERE seq > ? ORDER BY seq LIMIT 1000`, after)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if err := fn(r); err != nil {
				return err
			}
			after, _ = r["seq"].(int64)
		}
		if len(rows) < 1000 {
			return nil
		}
	}
}

// CountTx counts the recorded changes.
func CountTx(ctx context.Context, tx *sql.Tx) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_change`).Scan(&n)
	return n, err
}

// LoadTx writes one change of an export, keeping its number (undo refers
// to it).
func LoadTx(ctx context.Context, tx *sql.Tx, r storage.Row, user func(string) string) error {
	if v := storage.Str(r, "user_id"); v != "" {
		r["user_id"] = user(v)
	}
	return storage.Insert(ctx, tx, "INSERT INTO audit_change", changeColumns, r)
}

// ForgetNameTx removes the name from every change of one record, for a person
// whose details must not outlive their deletion (LEND-020). The changes stay.
func ForgetNameTx(ctx context.Context, tx *sql.Tx, entity, entityID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE audit_change SET old_json=json_remove(old_json, '$.name'), new_json=json_remove(new_json, '$.name')
		WHERE entity=? AND entity_id=?`, entity, entityID)
	return err
}

// ClearTx deletes the whole history.
func ClearTx(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM audit_change`)
	return err
}
