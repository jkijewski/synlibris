// Package lending is the lending and borrowing module (LEND-010..090, design
// 06 and 13): the family's own friends list, entered by hand, loans of
// copies out to friends and in from them, returns, extensions, the "due
// soon" and "overdue" lists shown in the apps, and prepared reminder texts.
// SynLibris never sends anything itself: no push, no email, no SMS.
//
// The module owns lend_friend and lend_loan; copy statuses stay with the
// catalogue, which it asks in the same transaction.
package lending

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/settings"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Directions of a loan.
const (
	Out = "out" // our copy is at a friend's place
	In  = "in"  // a friend's copy is at our place
)

// States of a loan as the apps show it (LEND-070, LEND-080).
const (
	StateOpen     = "open"
	StateDueSoon  = "due_soon"
	StateOverdue  = "overdue"
	StateReturned = "returned"
)

// Periods offered when lending (LEND-030); "none" means no return date.
var Periods = []string{"2w", "1m", "3m", "none"}

// DeletedName stands for a deleted friend in the history (LEND-020).
const DeletedName = "deleted contact"

// Service implements the use cases.
type Service struct {
	DB       *storage.DB
	Clock    platform.Clock
	Catalog  *catalog.Service
	Settings *settings.Store
	Loc      *time.Location // the NAS's time zone for dates; nil = local
}

func (s *Service) loc() *time.Location {
	if s.Loc != nil {
		return s.Loc
	}
	return time.Local
}

// today is the NAS's local date at midnight UTC, for date arithmetic.
func (s *Service) today() time.Time {
	y, m, d := s.Clock.Now().In(s.loc()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

const dateLayout = "2006-01-02"

func parseDate(v string) (time.Time, bool) {
	t, err := time.Parse(dateLayout, v)
	return t, err == nil
}

func clean(v string, max int) string {
	v = strings.TrimSpace(v)
	if utf8.RuneCountInString(v) > max {
		v = string([]rune(v)[:max])
	}
	return v
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func editor(a identity.Actor) error {
	if !a.CanEdit() {
		return platform.Forbidden("Only the owner and family members can see or change loans.")
	}
	return nil
}

// Defaults are the family-wide lending settings (LEND-030, LEND-080).
type Defaults struct {
	Period      string   `json:"default_period"`
	DueSoonDays int      `json:"due_soon_days"`
	Periods     []string `json:"periods"`
}

// Defaults returns the saved defaults.
func (s *Service) Defaults(ctx context.Context) Defaults {
	l := s.Settings.Lending(ctx)
	return Defaults{Period: l.DefaultPeriod, DueSoonDays: l.DueSoonDays, Periods: Periods}
}

// dueFrom turns a period ("2w", "1m", "3m", "none"), a date (YYYY-MM-DD) or
// "" (the default) into a due date; "" result = no date.
func (s *Service) dueFrom(ctx context.Context, v string, from time.Time) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "default" {
		v = s.Defaults(ctx).Period
	}
	switch v {
	case "none":
		return "", nil
	case "2w":
		return from.AddDate(0, 0, 14).Format(dateLayout), nil
	case "1m":
		return from.AddDate(0, 1, 0).Format(dateLayout), nil
	case "3m":
		return from.AddDate(0, 3, 0).Format(dateLayout), nil
	}
	d, ok := parseDate(v)
	if !ok {
		return "", platform.Invalid("bad_due", "Choose 2 weeks, 1 month, 3 months, no date, or a date.")
	}
	if d.Before(s.today()) {
		return "", platform.Invalid("due_in_past", "The return date is in the past.")
	}
	return d.Format(dateLayout), nil
}

var errNoRows = sql.ErrNoRows

func isNoRows(err error) bool { return errors.Is(err, errNoRows) }

// record writes a history entry for a loan or friend change.
func record(ctx context.Context, tx *sql.Tx, now time.Time, a identity.Actor, entity, id, itemID, op string, old, new any) error {
	return audit.Record(ctx, tx, now, a, entity, id, itemID, op, old, new)
}
