// Package identity holds users, roles, web sessions, phone pairing and device
// tokens (ACC-010..080, FAM-010).
package identity

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Roles.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

// Policy values from the specs.
const (
	MinPasswordLen  = 8                // ACC-010 (specs 0.2)
	MaxFailures     = 5                // ACC-020, per device
	MaxAllFailures  = 50               // ACC-020, all devices together
	FailureWindow   = 15 * time.Minute // ACC-020
	SessionLifetime = 12 * time.Hour
	PairingValidity = 10 * time.Minute // ACC-050
)

// Actor is the authenticated caller of a use case.
type Actor struct {
	UserID   string
	Role     string
	Name     string
	DeviceID string // empty for web sessions
}

// IsOwner reports whether the actor is the owner.
func (a Actor) IsOwner() bool { return a.Role == RoleOwner }

// CanEdit reports whether the actor may change the catalogue (FAM-010).
func (a Actor) CanEdit() bool { return a.Role == RoleOwner || a.Role == RoleMember }

// User is an account.
type User struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	Name      string `json:"name"`
	Email     string `json:"email,omitempty"`
	Phone     string `json:"phone,omitempty"`
	CreatedAt string `json:"created_at"`
	Devices   int    `json:"devices"`
}

// Device is a paired phone.
type Device struct {
	ID         string `json:"id"`
	UserID     string `json:"user_id"`
	UserName   string `json:"user_name"`
	Name       string `json:"name"`
	PairedAt   string `json:"paired_at"`
	LastUsedAt string `json:"last_used_at,omitempty"`
}

// Service implements the identity use cases.
type Service struct {
	DB    *storage.DB
	Clock platform.Clock

	// OnOwnerPassword, if set, is called with the owner's password after a
	// successful sign-in and after the password is set (EXP-110: the API-key
	// encryption key is kept wrapped with it).
	OnOwnerPassword func(ctx context.Context, password string)

	// OnUserRemoved, if set, runs inside RemoveUser's transaction, so other
	// modules can end what the person left open (their shared lists, SHARE-020).
	OnUserRemoved func(ctx context.Context, tx *sql.Tx, now time.Time, userID string) error

	// loginMu runs one password check at a time: parallel requests can
	// neither slip past the failure count (ACC-020) nor run many Argon2id
	// hashes (19 MiB each) at once on a 2 GB NAS.
	loginMu sync.Mutex
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *Service) now() time.Time { return s.Clock.Now() }

// SetOwner creates the owner, or sets a new password for the existing owner.
// Setting a new password ends all web sessions but keeps paired phones (ACC-010, ACC-030).
func (s *Service) SetOwner(ctx context.Context, name, password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLen {
		return platform.Invalid("password_too_short", "The password must have at least 8 characters.")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	now := storage.Now(s.now())
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM identity_user WHERE role='owner' AND deleted_at IS NULL`).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if strings.TrimSpace(name) == "" {
			return platform.Invalid("name_required", "The owner needs a name.")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO identity_user (id, role, name, password_hash, created_at, updated_at) VALUES (?, 'owner', ?, ?, ?, ?)`,
			platform.NewID(), strings.TrimSpace(name), hash, now, now)
	case err == nil:
		q := `UPDATE identity_user SET password_hash=?, updated_at=? WHERE id=?`
		args := []any{hash, now, id}
		if strings.TrimSpace(name) != "" {
			q = `UPDATE identity_user SET password_hash=?, updated_at=?, name=? WHERE id=?`
			args = []any{hash, now, strings.TrimSpace(name), id}
		}
		if _, err = tx.ExecContext(ctx, q, args...); err == nil {
			_, err = tx.ExecContext(ctx, `DELETE FROM identity_session WHERE user_id=?`, id)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, `DELETE FROM identity_login_failure`)
		}
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.OnOwnerPassword != nil {
		s.OnOwnerPassword(ctx, password)
	}
	return nil
}

// HasOwner reports whether an owner exists.
func (s *Service) HasOwner(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM identity_user WHERE role='owner' AND deleted_at IS NULL`).Scan(&n)
	return n > 0, err
}

// Session is a web login.
type Session struct {
	Token string
	CSRF  string
	User  User
}

// Login checks the owner's name and password (ACC-020). Only the owner can log in.
// source is the address of the device: wrong passwords from one device do not
// lock out the others, up to MaxAllFailures in total.
func (s *Service) Login(ctx context.Context, name, password, source string) (*Session, error) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	now := s.now()
	var fails, all int
	if err := s.DB.W.QueryRowContext(ctx, `SELECT COALESCE(SUM(source=?),0), COUNT(*) FROM identity_login_failure WHERE at > ?`, source, storage.Now(now.Add(-FailureWindow))).Scan(&fails, &all); err != nil {
		return nil, err
	}
	if fails >= MaxFailures || all >= MaxAllFailures {
		return nil, &platform.Error{Kind: platform.ErrLocked, Code: "locked", Message: "Too many wrong passwords. Try again in 15 minutes."}
	}
	var u User
	var hash sql.NullString
	err := s.DB.W.QueryRowContext(ctx, `SELECT id, role, name, password_hash FROM identity_user WHERE role='owner' AND deleted_at IS NULL`).Scan(&u.ID, &u.Role, &u.Name, &hash)
	ok := err == nil && hash.Valid && strings.EqualFold(strings.TrimSpace(name), u.Name) && CheckPassword(hash.String, password)
	if !ok {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		// the lockout counts on this row: a failed write fails the login
		if _, err := s.DB.W.ExecContext(ctx, `INSERT INTO identity_login_failure (at, source) VALUES (?, ?)`, storage.Now(now), source); err != nil {
			return nil, err
		}
		_, err = s.DB.W.ExecContext(ctx, `DELETE FROM identity_login_failure WHERE at < ?`, storage.Now(now.Add(-24*time.Hour)))
		platform.BestEffort("prune login failures", err)
		return nil, &platform.Error{Kind: platform.ErrUnauthorized, Code: "bad_login", Message: "Wrong name or password."}
	}
	sess := &Session{Token: platform.RandomToken(32), CSRF: platform.RandomToken(16), User: u}
	_, err = s.DB.W.ExecContext(ctx, `INSERT INTO identity_session VALUES (?, ?, ?, ?, ?)`, hashToken(sess.Token), u.ID, sess.CSRF, storage.Now(now), storage.Now(now.Add(SessionLifetime)))
	if err != nil {
		return nil, err
	}
	_, err = s.DB.W.ExecContext(ctx, `DELETE FROM identity_session WHERE expires_at < ?`, storage.Now(now))
	platform.BestEffort("prune expired sessions", err)
	if s.OnOwnerPassword != nil {
		s.OnOwnerPassword(ctx, password)
	}
	return sess, nil
}

// Logout ends a web session.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.DB.W.ExecContext(ctx, `DELETE FROM identity_session WHERE token_hash=?`, hashToken(token))
	return err
}

// SessionActor returns the actor and CSRF token for a session cookie.
func (s *Service) SessionActor(ctx context.Context, token string) (Actor, string, error) {
	var a Actor
	var csrf string
	err := s.DB.R.QueryRowContext(ctx, `SELECT u.id, u.role, u.name, s.csrf FROM identity_session s JOIN identity_user u ON u.id = s.user_id
		WHERE s.token_hash=? AND s.expires_at > ? AND u.deleted_at IS NULL AND u.role='owner'`, hashToken(token), storage.Now(s.now())).Scan(&a.UserID, &a.Role, &a.Name, &csrf)
	if err != nil {
		return Actor{}, "", platform.ErrUnauthorized
	}
	return a, csrf, nil
}

// DeviceActor authenticates a phone by its device token and records "last used"
// to the minute (ACC-060, ACC-070). Writes happen at most once a minute.
func (s *Service) DeviceActor(ctx context.Context, token string) (Actor, error) {
	var a Actor
	var last sql.NullString
	err := s.DB.R.QueryRowContext(ctx, `SELECT d.id, u.id, u.role, u.name, d.last_used_at FROM identity_device d JOIN identity_user u ON u.id=d.user_id
		WHERE d.token_hash=? AND u.deleted_at IS NULL`, hashToken(token)).Scan(&a.DeviceID, &a.UserID, &a.Role, &a.Name, &last)
	if err != nil {
		return Actor{}, &platform.Error{Kind: platform.ErrUnauthorized, Code: "unpaired", Message: "This phone was unpaired."}
	}
	now := s.now().Truncate(time.Minute)
	if !last.Valid || last.String < storage.Now(now) {
		_, err := s.DB.W.ExecContext(ctx, `UPDATE identity_device SET last_used_at=? WHERE id=?`, storage.Now(now), a.DeviceID)
		platform.BestEffort("device last used", err)
	}
	return a, nil
}

// ListUsers returns all accounts (owner only).
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.R.QueryContext(ctx, `SELECT u.id, u.role, u.name, COALESCE(u.email,''), COALESCE(u.phone,''), u.created_at,
		(SELECT COUNT(*) FROM identity_device d WHERE d.user_id=u.id) FROM identity_user u WHERE u.deleted_at IS NULL ORDER BY u.role='owner' DESC, u.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Role, &u.Name, &u.Email, &u.Phone, &u.CreatedAt, &u.Devices); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UserInput is used to create or edit a family member (ACC-040).
type UserInput struct {
	Role  *string `json:"role"`
	Name  *string `json:"name"`
	Email *string `json:"email"`
	Phone *string `json:"phone"`
}

func trimPtr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// CreateUser adds a family member; there is only one owner. Guest accounts
// are withdrawn: someone who borrows is a friend in the lending list.
func (s *Service) CreateUser(ctx context.Context, in UserInput) (User, error) {
	role, name := trimPtr(in.Role), trimPtr(in.Name)
	if role == "" {
		role = RoleMember
	}
	if role != RoleMember {
		return User{}, platform.Invalid("bad_role", "An account is a family member.")
	}
	if name == "" {
		return User{}, platform.Invalid("name_required", "Enter a name.")
	}
	now := storage.Now(s.now())
	u := User{ID: platform.NewID(), Role: role, Name: name, Email: trimPtr(in.Email), Phone: trimPtr(in.Phone), CreatedAt: now}
	_, err := s.DB.W.ExecContext(ctx, `INSERT INTO identity_user (id, role, name, email, phone, created_at, updated_at) VALUES (?, ?, ?, NULLIF(?,''), NULLIF(?,''), ?, ?)`,
		u.ID, u.Role, u.Name, u.Email, u.Phone, now, now)
	return u, err
}

// UpdateUser renames or edits contact details of a family member.
func (s *Service) UpdateUser(ctx context.Context, id string, in UserInput) error {
	if in.Name != nil && trimPtr(in.Name) == "" {
		return platform.Invalid("name_required", "Enter a name.")
	}
	res, err := s.DB.W.ExecContext(ctx, `UPDATE identity_user SET name=COALESCE(?, name), email=COALESCE(NULLIF(?, '-'), email), phone=COALESCE(NULLIF(?, '-'), phone), updated_at=?
		WHERE id=? AND deleted_at IS NULL`, nullStr(in.Name), dash(in.Email), dash(in.Phone), storage.Now(s.now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return platform.NotFound("No such account.")
	}
	return nil
}

func nullStr(p *string) any {
	if p == nil {
		return nil
	}
	return strings.TrimSpace(*p)
}

func dash(p *string) string {
	if p == nil {
		return "-"
	}
	return strings.TrimSpace(*p)
}

// RemoveUser removes a family member, unpairs all their phones and ends their
// shared lists (ACC-040, SHARE-020).
func (s *Service) RemoveUser(ctx context.Context, id string) error {
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role string
	if err := tx.QueryRowContext(ctx, `SELECT role FROM identity_user WHERE id=? AND deleted_at IS NULL`, id).Scan(&role); err != nil {
		return platform.NotFound("No such account.")
	}
	if role == RoleOwner {
		return platform.Forbidden("The owner cannot be removed.")
	}
	at := s.now()
	now := storage.Now(at)
	_, err = tx.ExecContext(ctx, `UPDATE identity_user SET deleted_at=?, updated_at=? WHERE id=?`, now, now, id)
	if err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM identity_device WHERE user_id=?`, id)
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM identity_pairing_code WHERE user_id=?`, id)
	}
	if err == nil && s.OnUserRemoved != nil {
		err = s.OnUserRemoved(ctx, tx, at, id)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// CreatePairingCode makes a one-time code for an account, valid 10 minutes (ACC-050).
func (s *Service) CreatePairingCode(ctx context.Context, userID string) (code string, expires time.Time, err error) {
	var n int
	if err = s.DB.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM identity_user WHERE id=? AND deleted_at IS NULL`, userID).Scan(&n); err != nil || n == 0 {
		return "", time.Time{}, platform.NotFound("No such account.")
	}
	code = platform.RandomToken(16)
	now := s.now()
	expires = now.Add(PairingValidity)
	_, err = s.DB.W.ExecContext(ctx, `INSERT INTO identity_pairing_code VALUES (?, ?, ?, ?, NULL)`, hashToken(code), userID, storage.Now(now), storage.Now(expires))
	return code, expires, err
}

// Paired is the result of pairing a phone.
type Paired struct {
	Token    string `json:"token"`
	DeviceID string `json:"device_id"`
	User     User   `json:"user"`
}

// Pair exchanges a one-time code for a device token of 256 random bits (ACC-060).
func (s *Service) Pair(ctx context.Context, code, deviceName string) (*Paired, error) {
	now := s.now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var userID, expires string
	var used sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT user_id, expires_at, used_at FROM identity_pairing_code WHERE code_hash=?`, hashToken(code)).Scan(&userID, &expires, &used)
	if err != nil || used.Valid || expires < storage.Now(now) {
		return nil, &platform.Error{Kind: platform.ErrUnauthorized, Code: "pairing_code_invalid", Message: "This pairing code is not valid any more. Ask the owner for a new QR code."}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE identity_pairing_code SET used_at=? WHERE code_hash=?`, storage.Now(now), hashToken(code)); err != nil {
		return nil, err
	}
	var u User
	if err := tx.QueryRowContext(ctx, `SELECT id, role, name, created_at FROM identity_user WHERE id=? AND deleted_at IS NULL`, userID).Scan(&u.ID, &u.Role, &u.Name, &u.CreatedAt); err != nil {
		return nil, platform.NotFound("The account was removed.")
	}
	deviceName = strings.TrimSpace(deviceName)
	if deviceName == "" {
		deviceName = "Phone"
	}
	if utf8.RuneCountInString(deviceName) > 60 {
		deviceName = string([]rune(deviceName)[:60])
	}
	p := &Paired{Token: platform.RandomToken(32), DeviceID: platform.NewID(), User: u}
	if _, err := tx.ExecContext(ctx, `INSERT INTO identity_device (id, user_id, name, token_hash, paired_at) VALUES (?, ?, ?, ?, ?)`,
		p.DeviceID, u.ID, deviceName, hashToken(p.Token), storage.Now(now)); err != nil {
		return nil, err
	}
	return p, tx.Commit()
}

// ListDevices returns all paired phones (ACC-070).
func (s *Service) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.DB.R.QueryContext(ctx, `SELECT d.id, d.user_id, u.name, d.name, d.paired_at, COALESCE(d.last_used_at,'') FROM identity_device d
		JOIN identity_user u ON u.id=d.user_id ORDER BY u.name, d.paired_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.UserID, &d.UserName, &d.Name, &d.PairedAt, &d.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Unpair removes one phone; it takes effect at once (ACC-080).
func (s *Service) Unpair(ctx context.Context, deviceID string) error {
	res, err := s.DB.W.ExecContext(ctx, `DELETE FROM identity_device WHERE id=?`, deviceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return platform.NotFound("No such phone.")
	}
	return nil
}

// UnpairAll removes every phone of an account (ACC-080).
func (s *Service) UnpairAll(ctx context.Context, userID string) (int64, error) {
	res, err := s.DB.W.ExecContext(ctx, `DELETE FROM identity_device WHERE user_id=?`, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// UserName returns a display name for history.
func (s *Service) UserName(ctx context.Context, id string) string {
	var n string
	_ = s.DB.R.QueryRowContext(ctx, `SELECT name FROM identity_user WHERE id=?`, id).Scan(&n)
	return n
}
