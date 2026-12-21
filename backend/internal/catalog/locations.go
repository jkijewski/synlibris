package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Locations are optional, flat text labels on copies ("B3", "Living room,
// top shelf"; CAT-080: just a label, no hierarchy). Until
// the first one exists the apps show no location field. A lent-out copy keeps
// its label: it is where the copy goes back to.

// Location is one label with the number of copies on it.
type Location struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Copies int    `json:"copies"`
}

// foldLabel compares labels regardless of case, accents and spacing.
func foldLabel(s string) string { return strings.Join(strings.Fields(platform.Fold(s)), " ") }

func cleanLabel(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", platform.Invalid("location_required", "Enter a name for the place.")
	}
	if len([]rune(s)) > 80 {
		return "", platform.Invalid("location_too_long", "Keep the place's name under 80 characters.")
	}
	return s, nil
}

// Locations lists every label, A–Z, with its copies (not former ones).
func (s *Service) Locations(ctx context.Context, a identity.Actor) ([]Location, error) {
	rows, err := s.DB.R.QueryContext(ctx, `SELECT l.id, l.name,
		(SELECT COUNT(*) FROM catalog_copy c JOIN catalog_item i ON i.id=c.item_id AND i.deleted_at IS NULL
		 WHERE c.location_id=l.id AND c.deleted_at IS NULL AND c.status <> 'former')
		FROM catalog_location l ORDER BY l.name_folded, l.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		var l Location
		if err := rows.Scan(&l.ID, &l.Name, &l.Copies); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// locationTx finds a label by name, creating it when new (typing a new name
// when saving creates it, CAT-080).
func (s *Service) locationTx(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, name string) (string, error) {
	name, err := cleanLabel(name)
	if err != nil {
		return "", err
	}
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM catalog_location WHERE name_folded=?`, foldLabel(name)).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	id = platform.NewID()
	if _, err := tx.ExecContext(ctx, `INSERT INTO catalog_location (id, name, name_folded, created_at) VALUES (?,?,?,?)`, id, name, foldLabel(name), storage.Now(now)); err != nil {
		return "", err
	}
	return id, audit.Record(ctx, tx, now, a, "location", id, "", "create", nil, map[string]any{"name": name})
}

// CreateLocation adds a label (or returns the one with that name).
func (s *Service) CreateLocation(ctx context.Context, a identity.Actor, name string) (*Location, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can add places.")
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.locationTx(ctx, tx, a, now, name)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.location(ctx, id)
}

func (s *Service) location(ctx context.Context, id string) (*Location, error) {
	all, err := s.Locations(ctx, identity.Actor{})
	if err != nil {
		return nil, err
	}
	for _, l := range all {
		if l.ID == id {
			return &l, nil
		}
	}
	return nil, platform.NotFound("No such place.")
}

// RenameLocation changes a label. Renaming it to another label's name merges
// the two: its copies move there.
func (s *Service) RenameLocation(ctx context.Context, a identity.Actor, id, name string) (*Location, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can rename places.")
	}
	name, err := cleanLabel(name)
	if err != nil {
		return nil, err
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var old string
	if err := tx.QueryRowContext(ctx, `SELECT name FROM catalog_location WHERE id=?`, id).Scan(&old); err != nil {
		return nil, platform.NotFound("No such place.")
	}
	var other string
	err = tx.QueryRowContext(ctx, `SELECT id FROM catalog_location WHERE name_folded=? AND id<>?`, foldLabel(name), id).Scan(&other)
	switch {
	case err == nil:
		if _, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET location_id=?, updated_at=? WHERE location_id=?`, other, storage.Now(now), id); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_location WHERE id=?`, id); err != nil {
			return nil, err
		}
		if err := audit.Record(ctx, tx, now, a, "location", id, "", "merge", map[string]any{"name": old}, map[string]any{"into": other, "name": name}); err != nil {
			return nil, err
		}
		id = other
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `UPDATE catalog_location SET name=?, name_folded=? WHERE id=?`, name, foldLabel(name), id); err != nil {
			return nil, err
		}
		if err := audit.Record(ctx, tx, now, a, "location", id, "", "update", map[string]any{"name": old}, map[string]any{"name": name}); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.location(ctx, id)
}

// DeleteLocation removes a label that no copy uses any more (former and
// deleted copies lose it).
func (s *Service) DeleteLocation(ctx context.Context, a identity.Actor, id string) error {
	if !a.CanEdit() {
		return platform.Forbidden("Only the owner and family members can delete places.")
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	if err := tx.QueryRowContext(ctx, `SELECT name FROM catalog_location WHERE id=?`, id).Scan(&name); err != nil {
		return platform.NotFound("No such place.")
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_copy c JOIN catalog_item i ON i.id=c.item_id AND i.deleted_at IS NULL
		WHERE c.location_id=? AND c.deleted_at IS NULL AND c.status <> 'former'`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return &platform.Error{Kind: platform.ErrConflict, Code: "location_in_use", Message: "Move the copies on this place somewhere else first."}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET location_id=NULL WHERE location_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_location WHERE id=?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, now, a, "location", id, "", "delete", map[string]any{"name": name}, nil); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveInput puts copies of an item on a place (the Move purpose, CAT-090).
type MoveInput struct {
	Location string `json:"location"`          // label; created when new
	CopyID   string `json:"copy_id,omitempty"` // one copy; default every copy that is not former
}

// Move sets the place of an item's copies and returns the item.
func (s *Service) Move(ctx context.Context, a identity.Actor, itemID string, in MoveInput) (*Item, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can move items.")
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var deleted sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT deleted_at FROM catalog_item WHERE id=?`, itemID).Scan(&deleted); err != nil || deleted.Valid {
		return nil, platform.NotFound("No such item.")
	}
	loc, err := s.locationTx(ctx, tx, a, now, in.Location)
	if err != nil {
		return nil, err
	}
	q := `SELECT id, COALESCE(location_id,'') FROM catalog_copy WHERE item_id=? AND deleted_at IS NULL AND status <> 'former'`
	args := []any{itemID}
	if in.CopyID != "" {
		q += ` AND id=?`
		args = append(args, in.CopyID)
	}
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	type cp struct{ id, loc string }
	var list []cp
	for rows.Next() {
		var c cp
		if err := rows.Scan(&c.id, &c.loc); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, c)
	}
	rows.Close()
	if len(list) == 0 {
		return nil, platform.Invalid("no_copy_to_move", "This item has no copy in the library to move.")
	}
	for _, c := range list {
		if c.loc == loc {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET location_id=?, version=version+1, updated_at=? WHERE id=?`, loc, storage.Now(now), c.id); err != nil {
			return nil, err
		}
		if err := audit.Record(ctx, tx, now, a, "copy", c.id, itemID, "update", map[string]any{"location_id": c.loc}, map[string]any{"location_id": loc}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, itemID)
}
