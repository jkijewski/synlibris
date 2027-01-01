package lending

import (
	"context"
	"database/sql"
	"net/mail"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Friend is one entry of the family's friends list (LEND-010). Contact
// details stay on the NAS; the apps show them and keep no copy (LEND-020).
type Friend struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	Note     string `json:"note,omitempty"`
	Channel  string `json:"channel,omitempty"` // sms, email or "" (a hint only)
	Deleted  bool   `json:"deleted,omitempty"`
	LastUsed string `json:"last_used,omitempty"` // start of the latest loan
	HasOut   int    `json:"has_from_us"`         // open loans out to them
	HasIn    int    `json:"we_have"`             // open loans in from them
}

// FriendInput creates or changes a friend; nil fields stay as they are.
type FriendInput struct {
	Name    *string `json:"name"`
	Phone   *string `json:"phone"`
	Email   *string `json:"email"`
	Note    *string `json:"note"`
	Channel *string `json:"channel"`
}

func (in *FriendInput) check(creating bool) error {
	if in.Name != nil {
		*in.Name = clean(*in.Name, 120)
	}
	if creating && (in.Name == nil || *in.Name == "") || in.Name != nil && *in.Name == "" {
		return platform.Invalid("name_required", "Enter the friend's name.")
	}
	if in.Phone != nil {
		*in.Phone = clean(*in.Phone, 40)
		for _, r := range *in.Phone {
			if !strings.ContainsRune("+0123456789 -()/.", r) {
				return platform.Invalid("bad_phone", "The phone number has characters a phone number does not have.")
			}
		}
	}
	if in.Email != nil {
		*in.Email = clean(*in.Email, 200)
		if *in.Email != "" {
			if a, err := mail.ParseAddress(*in.Email); err != nil || a.Address != *in.Email {
				return platform.Invalid("bad_email", "This does not look like an email address.")
			}
		}
	}
	if in.Note != nil {
		*in.Note = clean(*in.Note, 500)
	}
	if in.Channel != nil {
		*in.Channel = strings.TrimSpace(*in.Channel)
		if *in.Channel == "none" {
			*in.Channel = ""
		}
		if *in.Channel != "" && *in.Channel != "sms" && *in.Channel != "email" {
			return platform.Invalid("bad_channel", "Choose SMS, email or none.")
		}
	}
	return nil
}

const friendCols = `f.id, COALESCE(f.name,''), COALESCE(f.phone,''), COALESCE(f.email,''), COALESCE(f.note,''), f.channel, f.deleted_at IS NOT NULL,
	COALESCE((SELECT MAX(l.created_at) FROM lend_loan l WHERE l.friend_id=f.id),''),
	(SELECT COUNT(*) FROM lend_loan l WHERE l.friend_id=f.id AND l.returned_at IS NULL AND l.direction='out'),
	(SELECT COUNT(*) FROM lend_loan l WHERE l.friend_id=f.id AND l.returned_at IS NULL AND l.direction='in')`

type scanner interface{ Scan(dest ...any) error }

func scanFriend(r scanner) (*Friend, error) {
	var f Friend
	if err := r.Scan(&f.ID, &f.Name, &f.Phone, &f.Email, &f.Note, &f.Channel, &f.Deleted, &f.LastUsed, &f.HasOut, &f.HasIn); err != nil {
		return nil, err
	}
	if f.Deleted {
		f.Name = DeletedName
	}
	return &f, nil
}

// Friends lists the friends list; with q, names that start with it come
// first, then names containing it, each most recently used first (LEND-010:
// existing friends are suggested before "+ New friend").
func (s *Service) Friends(ctx context.Context, a identity.Actor, q string, limit int) ([]Friend, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	fq := platform.Fold(strings.TrimSpace(q))
	where, args := "f.deleted_at IS NULL", []any{}
	if fq != "" {
		where += ` AND (f.name_folded LIKE ? ESCAPE '\' OR f.name_folded LIKE ? ESCAPE '\')`
		e := likeEscape(fq)
		args = append(args, e+"%", "% "+e+"%")
	}
	args = append(args, likeEscape(fq)+"%", limit)
	rows, err := s.DB.R.QueryContext(ctx, `SELECT `+friendCols+` FROM lend_friend f WHERE `+where+`
		ORDER BY f.name_folded LIKE ? ESCAPE '\' DESC, (SELECT MAX(l.created_at) FROM lend_loan l WHERE l.friend_id=f.id) DESC NULLS LAST, f.name_folded LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Friend{}
	for rows.Next() {
		f, err := scanFriend(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

func likeEscape(v string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
}

func (s *Service) friend(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (*Friend, error) {
	f, err := scanFriend(q.QueryRowContext(ctx, `SELECT `+friendCols+` FROM lend_friend f WHERE f.id=?`, id))
	if isNoRows(err) {
		return nil, platform.NotFound("No such friend.")
	}
	return f, err
}

// CreateFriend adds a friend (LEND-010).
func (s *Service) CreateFriend(ctx context.Context, a identity.Actor, in FriendInput) (*Friend, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.createFriendTx(ctx, tx, a, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.friend(ctx, s.DB.R, id)
}

func (s *Service) createFriendTx(ctx context.Context, tx *sql.Tx, a identity.Actor, in FriendInput) (string, error) {
	if err := in.check(true); err != nil {
		return "", err
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	now := s.Clock.Now()
	ts := storage.Now(now)
	id := platform.NewID()
	_, err := tx.ExecContext(ctx, `INSERT INTO lend_friend (id, name, name_folded, phone, email, note, channel, created_by, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		id, *in.Name, platform.Fold(*in.Name), nz(str(in.Phone)), nz(str(in.Email)), nz(str(in.Note)), str(in.Channel), a.UserID, ts, ts)
	if err != nil {
		return "", err
	}
	return id, record(ctx, tx, now, a, "friend", id, "", "create", nil, map[string]any{"name": *in.Name})
}

// UpdateFriend changes a friend's details.
func (s *Service) UpdateFriend(ctx context.Context, a identity.Actor, id string, in FriendInput) (*Friend, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	if err := in.check(false); err != nil {
		return nil, err
	}
	f, err := s.friend(ctx, s.DB.R, id)
	if err != nil {
		return nil, err
	}
	if f.Deleted {
		return nil, platform.NotFound("This friend was deleted.")
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	set := func(p *string) any {
		if p == nil {
			return nil
		}
		return *p
	}
	var folded any
	if in.Name != nil {
		folded = platform.Fold(*in.Name)
	}
	// "" clears a field; nil keeps it
	_, err = tx.ExecContext(ctx, `UPDATE lend_friend SET name=COALESCE(?, name), name_folded=COALESCE(?, name_folded),
		phone=CASE WHEN ? THEN NULLIF(?, '') ELSE phone END, email=CASE WHEN ? THEN NULLIF(?, '') ELSE email END,
		note=CASE WHEN ? THEN NULLIF(?, '') ELSE note END, channel=COALESCE(?, channel), updated_at=? WHERE id=?`,
		set(in.Name), folded, in.Phone != nil, set(in.Phone), in.Email != nil, set(in.Email), in.Note != nil, set(in.Note), set(in.Channel), storage.Now(now), id)
	if err != nil {
		return nil, err
	}
	if err := record(ctx, tx, now, a, "friend", id, "", "update", nil, map[string]any{"name": set(in.Name)}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.friend(ctx, s.DB.R, id)
}

// DeleteFriend removes a friend's name and contact details; their loan
// history stays, shown as "deleted contact" (LEND-020). A friend who still
// has something from us, or whose item we still have, cannot be deleted.
func (s *Service) DeleteFriend(ctx context.Context, a identity.Actor, id string) error {
	if err := editor(a); err != nil {
		return err
	}
	f, err := s.friend(ctx, s.DB.R, id)
	if err != nil {
		return err
	}
	if f.Deleted {
		return nil
	}
	if f.HasOut > 0 || f.HasIn > 0 {
		return platform.Invalid("open_loans", f.Name+" still has a loan open. Mark it returned first.")
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ts := storage.Now(now)
	if _, err := tx.ExecContext(ctx, `UPDATE lend_friend SET name=NULL, name_folded=NULL, phone=NULL, email=NULL, note=NULL, channel='', deleted_at=?, updated_at=? WHERE id=?`,
		ts, ts, id); err != nil {
		return err
	}
	if err := record(ctx, tx, now, a, "friend", id, "", "delete", nil, nil); err != nil {
		return err
	}
	if err := audit.ForgetNameTx(ctx, tx, "friend", id); err != nil {
		return err
	}
	return tx.Commit()
}

// ForgetDeletedTx takes the names of deleted friends out of the history
// (LEND-020): after an undone import, and after loading an export made before
// 1.0.2, whose history still has them.
func (s *Service) ForgetDeletedTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM lend_friend WHERE deleted_at IS NOT NULL`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := audit.ForgetNameTx(ctx, tx, "friend", id); err != nil {
			return err
		}
	}
	return nil
}

// FriendPage is what a friend has from us, what we have from them, and the
// history (LEND-020).
type FriendPage struct {
	Friend  Friend `json:"friend"`
	HasOut  []Loan `json:"has_from_us"`
	WeHave  []Loan `json:"we_have"`
	History []Loan `json:"history"`
}

// Page returns a friend's page.
func (s *Service) Page(ctx context.Context, a identity.Actor, id string) (*FriendPage, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	f, err := s.friend(ctx, s.DB.R, id)
	if err != nil {
		return nil, err
	}
	all, err := s.List(ctx, a, Query{FriendID: id, State: "all"})
	if err != nil {
		return nil, err
	}
	p := &FriendPage{Friend: *f, HasOut: []Loan{}, WeHave: []Loan{}, History: []Loan{}}
	for _, l := range all {
		switch {
		case l.State == StateReturned:
			p.History = append(p.History, l)
		case l.Direction == Out:
			p.HasOut = append(p.HasOut, l)
		default:
			p.WeHave = append(p.WeHave, l)
		}
	}
	return p, nil
}
