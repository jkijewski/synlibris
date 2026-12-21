package catalog

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// AddCopyTx adds a copy inside the caller's transaction (import: "add a copy").
func (s *Service) AddCopyTx(ctx context.Context, tx *sql.Tx, a identity.Actor, itemID string, in CopyInput) (string, error) {
	return s.addCopyTx(ctx, tx, a, s.Clock.Now(), itemID, in)
}

func (s *Service) addCopyTx(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, itemID string, in CopyInput) (string, error) {
	status := StatusInLibrary
	if in.Status != nil {
		status = *in.Status
	}
	if status != StatusInLibrary && status != StatusBorrowed {
		return "", platform.Invalid("bad_status", "A new copy is in the library or borrowed.")
	}
	if in.Condition != nil && *in.Condition != "" && !Conditions[*in.Condition] {
		return "", platform.Invalid("bad_condition", "Unknown condition.")
	}
	if err := checkValues(&in); err != nil {
		return "", err
	}
	if in.Location != nil && strings.TrimSpace(*in.Location) != "" {
		loc, err := s.locationTx(ctx, tx, a, now, *in.Location)
		if err != nil {
			return "", err
		}
		in.LocationID = &loc
	}
	id := platform.NewID()
	ts := storage.Now(now)
	_, err := tx.ExecContext(ctx, `INSERT INTO catalog_copy (id, item_id, status, location_id, condition, purchase_date, purchase_price, current_value, notes, created_by, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, id, itemID, status, nzp(in.LocationID), nzp(in.Condition), nzp(in.PurchaseDate), in.PurchasePrice, in.CurrentValue,
		nzp(in.Notes), a.UserID, ts, ts)
	if err != nil {
		return "", err
	}
	if status == StatusInLibrary && s.CopyAdded != nil {
		if err := s.CopyAdded(ctx, tx, a, now, itemID); err != nil {
			return "", err
		}
	}
	return id, audit.Record(ctx, tx, now, a, "copy", id, itemID, "create", nil, map[string]any{"status": status})
}

// clearable maps CopyInput.Clear names to columns.
var clearable = map[string]string{"location": "location_id", "condition": "condition", "purchase_date": "purchase_date",
	"purchase_price": "purchase_price", "current_value": "current_value", "notes": "notes"}

// checkValues validates a copy's hand-entered values (CAT-120).
func checkValues(in *CopyInput) error {
	for _, v := range []*float64{in.PurchasePrice, in.CurrentValue} {
		if v != nil && (*v < 0 || *v > 1e9) {
			return platform.Invalid("bad_value", "Enter a price or value of 0 or more.")
		}
	}
	if in.PurchaseDate != nil && *in.PurchaseDate != "" {
		d := strings.TrimSpace(*in.PurchaseDate)
		ok := false
		for _, layout := range []string{"2006-01-02", "2006-01", "2006"} {
			if _, err := time.Parse(layout, d); err == nil {
				ok = true
			}
		}
		if !ok {
			return platform.Invalid("bad_date", "Enter the purchase date as YYYY-MM-DD, YYYY-MM or YYYY.")
		}
		in.PurchaseDate = &d
	}
	if in.Notes != nil && len(*in.Notes) > 5000 {
		return platform.Invalid("notes_too_long", "Keep copy notes under 5000 characters.")
	}
	return nil
}

func nzp(p *string) any {
	if p == nil || strings.TrimSpace(*p) == "" {
		return nil
	}
	return strings.TrimSpace(*p)
}

func (s *Service) copies(ctx context.Context, itemID string) ([]Copy, error) {
	rows, err := s.DB.R.QueryContext(ctx, `SELECT c.id, c.item_id, c.status, COALESCE(c.former_reason,''), COALESCE(c.former_date,''), COALESCE(c.former_to,''), c.former_price,
		COALESCE(c.location_id,''), COALESCE(l.name,''), COALESCE(c.condition,''), COALESCE(c.purchase_date,''), c.purchase_price, c.current_value, COALESCE(c.notes,''),
		c.version, c.created_at FROM catalog_copy c LEFT JOIN catalog_location l ON l.id=c.location_id WHERE c.item_id=? AND c.deleted_at IS NULL ORDER BY c.created_at`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Copy{}
	for rows.Next() {
		var c Copy
		var fp, pp, cv sql.NullFloat64
		if err := rows.Scan(&c.ID, &c.ItemID, &c.Status, &c.FormerReason, &c.FormerDate, &c.FormerTo, &fp, &c.LocationID, &c.Location, &c.Condition,
			&c.PurchaseDate, &pp, &cv, &c.Notes, &c.Version, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.FormerPrice, c.PurchasePrice, c.CurrentValue = fptr(fp), fptr(pp), fptr(cv)
		out = append(out, c)
	}
	return out, rows.Err()
}

func fptr(f sql.NullFloat64) *float64 {
	if !f.Valid {
		return nil
	}
	v := f.Float64
	return &v
}

// AddCopy adds another physical copy of an item.
func (s *Service) AddCopy(ctx context.Context, a identity.Actor, itemID string, in CopyInput) (*Item, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can add copies.")
	}
	if _, err := s.Get(ctx, a, itemID); err != nil {
		return nil, err
	}
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := s.addCopyTx(ctx, tx, a, s.Clock.Now(), itemID, in); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, itemID)
}

func (s *Service) copyRow(ctx context.Context, id string) (*Copy, error) {
	var c Copy
	var reason, loc sql.NullString
	err := s.DB.R.QueryRowContext(ctx, `SELECT id, item_id, status, former_reason, location_id, version FROM catalog_copy WHERE id=? AND deleted_at IS NULL`, id).
		Scan(&c.ID, &c.ItemID, &c.Status, &reason, &loc, &c.Version)
	if err != nil {
		return nil, platform.NotFound("No such copy.")
	}
	c.FormerReason, c.LocationID = reason.String, loc.String
	return &c, nil
}

// UpdateCopy edits a copy's hand-entered fields. Status changes go through
// RemoveCopy (former) or lending (lent out) (CAT-040).
func (s *Service) UpdateCopy(ctx context.Context, a identity.Actor, id string, ifVersion int, in CopyInput) (*Item, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can edit copies.")
	}
	c, err := s.copyRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if ifVersion != 0 && ifVersion != c.Version {
		return nil, &PreconditionError{Version: c.Version}
	}
	if in.Status != nil {
		return nil, platform.Invalid("status_readonly", "Change the status by lending, returning or removing the copy.")
	}
	if in.Condition != nil && *in.Condition != "" && !Conditions[*in.Condition] {
		return nil, platform.Invalid("bad_condition", "Unknown condition.")
	}
	if err := checkValues(&in); err != nil {
		return nil, err
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if in.Location != nil {
		loc := ""
		if strings.TrimSpace(*in.Location) != "" {
			if loc, err = s.locationTx(ctx, tx, a, now, *in.Location); err != nil {
				return nil, err
			}
		} else {
			in.Clear = append(in.Clear, "location")
		}
		if loc != "" {
			in.LocationID = &loc
		}
	}
	sets := []string{"location_id=COALESCE(?, location_id)", "condition=COALESCE(?, condition)", "purchase_date=COALESCE(?, purchase_date)",
		"purchase_price=COALESCE(?, purchase_price)", "current_value=COALESCE(?, current_value)", "notes=COALESCE(?, notes)"}
	args := []any{nzp(in.LocationID), nzp(in.Condition), nzp(in.PurchaseDate), in.PurchasePrice, in.CurrentValue, nzp(in.Notes)}
	for _, f := range in.Clear {
		col, ok := clearable[f]
		if !ok {
			return nil, platform.Invalid("bad_clear", "Unknown field to clear: "+f)
		}
		sets = append(sets, col+"=NULL")
	}
	_, err = tx.ExecContext(ctx, `UPDATE catalog_copy SET `+strings.Join(sets, ", ")+`, version=version+1, updated_at=? WHERE id=?`, append(args, storage.Now(now), id)...)
	if err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, now, a, "copy", id, c.ItemID, "update", nil, in); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, c.ItemID)
}

// RemoveInput says why a copy leaves the library (CAT-050).
type RemoveInput struct {
	Reason string   `json:"reason"` // sold, given_away, lost, discarded, delete_record
	Date   string   `json:"date"`
	To     string   `json:"to"`
	Price  *float64 `json:"price"`
}

// RemoveCopy makes a copy former (keeping history and marks), or deletes the
// record when the user says it was a mistake (CAT-050).
func (s *Service) RemoveCopy(ctx context.Context, a identity.Actor, id string, in RemoveInput) (*Item, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can remove copies.")
	}
	c, err := s.copyRow(ctx, id)
	if err != nil {
		return nil, err
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	switch {
	case in.Reason == "delete_record":
		var createdBy string
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(created_by,'') FROM catalog_copy WHERE id=?`, id).Scan(&createdBy)
		if !a.IsOwner() && createdBy != a.UserID {
			return nil, platform.Forbidden("Only the owner, or the person who added it, can delete this record.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET deleted_at=?, updated_at=? WHERE id=?`, storage.Now(now), storage.Now(now), id); err != nil {
			return nil, err
		}
		if err := audit.Record(ctx, tx, now, a, "copy", id, c.ItemID, "delete", nil, nil); err != nil {
			return nil, err
		}
	case FormerReasons[in.Reason] && in.Reason != "returned_to_owner":
		if c.Status == StatusLentOut {
			return nil, platform.Invalid("on_loan", "This copy is lent out. Mark it returned first.")
		}
		date := in.Date
		if date == "" {
			date = now.Format("2006-01-02")
		}
		_, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET status='former', former_reason=?, former_date=?, former_to=?, former_price=?, version=version+1, updated_at=? WHERE id=?`,
			in.Reason, clean(date, 10), nz(clean(in.To, 200)), in.Price, storage.Now(now), id)
		if err != nil {
			return nil, err
		}
		if err := audit.Record(ctx, tx, now, a, "copy", id, c.ItemID, "former", map[string]any{"status": c.Status}, map[string]any{"status": StatusFormer, "reason": in.Reason}); err != nil {
			return nil, err
		}
	default:
		return nil, platform.Invalid("bad_reason", "Choose Sold, Gave away, Lost, Discarded or Delete the record.")
	}
	if s.CopyLeft != nil {
		if err := s.CopyLeft(ctx, tx, a, now, id, in.Reason); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, c.ItemID)
}
