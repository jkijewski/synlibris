package lending

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Loan is one loan as the apps show it (LEND-070).
type Loan struct {
	ID             string `json:"id"`
	Direction      string `json:"direction"` // out = lent out, in = borrowed
	ItemID         string `json:"item_id"`
	CopyID         string `json:"copy_id"`
	Title          string `json:"title"`
	HasCover       bool   `json:"has_cover"`
	FriendID       string `json:"friend_id"`
	FriendName     string `json:"friend_name"`
	StartedOn      string `json:"started_on"`
	DueOn          string `json:"due_on,omitempty"`
	DaysLeft       *int   `json:"days_left,omitempty"` // negative = days overdue; open loans with a date only
	State          string `json:"state"`               // open, due_soon, overdue, returned
	Reminders      bool   `json:"reminders"`
	DueSoonDays    int    `json:"due_soon_days"`
	Note           string `json:"note,omitempty"`
	LastRemindedAt string `json:"last_reminded_at,omitempty"`
	CreatedBy      string `json:"created_by,omitempty"` // who lent or borrowed it (name)
	CreatedByMe    bool   `json:"created_by_me"`
	CreatedAt      string `json:"created_at"`
	ReturnedAt     string `json:"returned_at,omitempty"`
	ReturnedBy     string `json:"returned_by,omitempty"`
	ReturnCond     string `json:"return_condition,omitempty"`
	ClosedReason   string `json:"closed_reason,omitempty"` // returned, or sold, lost … when the copy left
	Version        int    `json:"version"`
	createdByID    string
}

const loanCols = `l.id, l.direction, l.item_id, l.copy_id, l.friend_id, COALESCE(f.name,''), f.deleted_at IS NOT NULL, l.started_on, COALESCE(l.due_on,''),
	l.reminders, l.due_soon_days, COALESCE(l.note,''), COALESCE(l.last_reminded_at,''), COALESCE(l.created_by,''), COALESCE(cu.name,''), l.created_at,
	COALESCE(l.returned_at,''), COALESCE(ru.name,''), COALESCE(l.return_condition,''), COALESCE(l.closed_reason,''), l.version
	FROM lend_loan l JOIN lend_friend f ON f.id=l.friend_id LEFT JOIN identity_user cu ON cu.id=l.created_by LEFT JOIN identity_user ru ON ru.id=l.returned_by`

func (s *Service) scanLoan(r scanner, a identity.Actor, today time.Time) (*Loan, error) {
	var l Loan
	var fdel bool
	if err := r.Scan(&l.ID, &l.Direction, &l.ItemID, &l.CopyID, &l.FriendID, &l.FriendName, &fdel, &l.StartedOn, &l.DueOn, &l.Reminders, &l.DueSoonDays,
		&l.Note, &l.LastRemindedAt, &l.createdByID, &l.CreatedBy, &l.CreatedAt, &l.ReturnedAt, &l.ReturnedBy, &l.ReturnCond, &l.ClosedReason, &l.Version); err != nil {
		return nil, err
	}
	if fdel {
		l.FriendName = DeletedName
	}
	l.CreatedByMe = l.createdByID == a.UserID
	l.state(today)
	return &l, nil
}

// state works out open, due soon, overdue or returned (LEND-080).
func (l *Loan) state(today time.Time) {
	l.DaysLeft = nil
	switch {
	case l.ReturnedAt != "":
		l.State = StateReturned
		return
	case l.DueOn == "":
		l.State = StateOpen
		return
	}
	due, ok := parseDate(l.DueOn)
	if !ok {
		l.State = StateOpen
		return
	}
	n := int(due.Sub(today).Hours() / 24)
	l.DaysLeft = &n
	switch {
	case !l.Reminders:
		l.State = StateOpen
	case n < 0:
		l.State = StateOverdue
	case n <= l.DueSoonDays:
		l.State = StateDueSoon
	default:
		l.State = StateOpen
	}
}

// Query filters the loans list (LEND-070).
type Query struct {
	Direction string // out, in or "" (both)
	State     string // open (default; due soon and overdue included), overdue, due (due soon + overdue), returned, all
	FriendID  string
	ItemID    string
}

// List returns loans, open ones sorted overdue first, then by return date
// (no date last); returned ones newest first.
func (s *Service) List(ctx context.Context, a identity.Actor, q Query) ([]Loan, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	where, args := []string{"1=1"}, []any{}
	switch q.Direction {
	case "", Out, In:
		if q.Direction != "" {
			where = append(where, "l.direction=?")
			args = append(args, q.Direction)
		}
	default:
		return nil, platform.Invalid("bad_direction", "Direction is out or in.")
	}
	switch q.State {
	case "", StateOpen, StateOverdue, "due":
		where = append(where, "l.returned_at IS NULL")
	case StateReturned:
		where = append(where, "l.returned_at IS NOT NULL")
	case "all":
	default:
		return nil, platform.Invalid("bad_state", "State is open, due, overdue, returned or all.")
	}
	if q.FriendID != "" {
		where = append(where, "l.friend_id=?")
		args = append(args, q.FriendID)
	}
	if q.ItemID != "" {
		where = append(where, "l.item_id=?")
		args = append(args, q.ItemID)
	}
	rows, err := s.DB.R.QueryContext(ctx, `SELECT `+loanCols+` WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return nil, err
	}
	today := s.today()
	var out []Loan
	for rows.Next() {
		l, err := s.scanLoan(rows, a, today)
		if err != nil {
			rows.Close()
			return nil, err
		}
		switch q.State {
		case StateOverdue:
			if l.State != StateOverdue {
				continue
			}
		case "due":
			if l.State != StateOverdue && l.State != StateDueSoon {
				continue
			}
		}
		out = append(out, *l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.withItems(ctx, &out); err != nil {
		return nil, err
	}
	sortLoans(out)
	return out, nil
}

// withItems adds titles and covers, and leaves out loans of deleted items
// (they come back when the item is restored).
func (s *Service) withItems(ctx context.Context, ls *[]Loan) error {
	ids := make([]string, 0, len(*ls))
	for _, l := range *ls {
		ids = append(ids, l.ItemID)
	}
	bs, err := s.Catalog.Briefs(ctx, ids)
	if err != nil {
		return err
	}
	out := (*ls)[:0]
	for _, l := range *ls {
		b, ok := bs[l.ItemID]
		if !ok || b.Deleted {
			continue
		}
		l.Title, l.HasCover = b.Title, b.HasCover
		out = append(out, l)
	}
	if out == nil {
		out = []Loan{}
	}
	*ls = out
	return nil
}

func rank(l Loan) int {
	switch l.State {
	case StateOverdue:
		return 0
	case StateDueSoon:
		return 1
	case StateOpen:
		return 2
	}
	return 3
}

func sortLoans(ls []Loan) {
	sort.SliceStable(ls, func(i, j int) bool {
		a, b := ls[i], ls[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if a.State == StateReturned {
			return a.ReturnedAt > b.ReturnedAt
		}
		if (a.DueOn == "") != (b.DueOn == "") {
			return a.DueOn != ""
		}
		if a.DueOn != b.DueOn {
			return a.DueOn < b.DueOn
		}
		return a.StartedOn < b.StartedOn
	})
}

// Get returns one loan.
func (s *Service) Get(ctx context.Context, a identity.Actor, id string) (*Loan, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	l, err := s.scanLoan(s.DB.R.QueryRowContext(ctx, `SELECT `+loanCols+` WHERE l.id=?`, id), a, s.today())
	if isNoRows(err) {
		return nil, platform.NotFound("No such loan.")
	}
	if err != nil {
		return nil, err
	}
	ls := []Loan{*l}
	if err := s.withItems(ctx, &ls); err != nil {
		return nil, err
	}
	if len(ls) == 0 {
		return nil, platform.NotFound("No such loan.")
	}
	return &ls[0], nil
}

// NewInput lends a copy out (LEND-030) or records a borrowed one (LEND-050).
type NewInput struct {
	Direction string       `json:"direction"` // out or in
	ItemID    string       `json:"item_id"`   // out: a copy at home is chosen; in: a borrowed copy is added unless copy_id is given
	CopyID    string       `json:"copy_id"`
	FriendID  string       `json:"friend_id"`
	Friend    *FriendInput `json:"friend"` // "+ New friend": used when friend_id is empty
	Due       string       `json:"due"`    // 2w, 1m, 3m, none, YYYY-MM-DD; empty = the family default
	Note      string       `json:"note"`
}

// Create lends out or records a borrowed item.
func (s *Service) Create(ctx context.Context, a identity.Actor, in NewInput) (*Loan, error) {
	if err := editor(a); err != nil {
		return nil, err
	}
	if in.Direction != Out && in.Direction != In {
		return nil, platform.Invalid("bad_direction", "Direction is out (lend) or in (borrowed).")
	}
	if in.ItemID == "" && in.CopyID == "" {
		return nil, platform.Invalid("no_item", "Say which item or copy.")
	}
	today := s.today()
	due, err := s.dueFrom(ctx, in.Due, today)
	if err != nil {
		return nil, err
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	friendID := in.FriendID
	if friendID == "" {
		if in.Friend == nil {
			return nil, platform.Invalid("no_friend", "Choose a friend or add a new one.")
		}
		if friendID, err = s.createFriendTx(ctx, tx, a, *in.Friend); err != nil {
			return nil, err
		}
	} else {
		var del bool
		err := tx.QueryRowContext(ctx, `SELECT deleted_at IS NOT NULL FROM lend_friend WHERE id=?`, friendID).Scan(&del)
		if isNoRows(err) || del {
			return nil, platform.NotFound("No such friend.")
		}
		if err != nil {
			return nil, err
		}
	}
	var c *catalog.CopyRef
	if in.Direction == Out {
		c, err = s.copyToLend(ctx, tx, in)
	} else {
		c, err = s.copyBorrowed(ctx, tx, a, in)
	}
	if err != nil {
		return nil, err
	}
	if c.ItemDeleted {
		return nil, platform.NotFound("No such item.")
	}
	if in.Direction == Out {
		err = s.Catalog.SetLoanStatusTx(ctx, tx, a, now, c.ID, catalog.LoanStatus{From: catalog.StatusInLibrary, To: catalog.StatusLentOut, Op: "lent"})
		if err != nil {
			return nil, err
		}
	}
	var open int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM lend_loan WHERE copy_id=? AND returned_at IS NULL`, c.ID).Scan(&open); err != nil {
		return nil, err
	}
	if open > 0 {
		return nil, platform.Invalid("on_loan", "This copy already has an open loan.")
	}
	id := platform.NewID()
	ts := storage.Now(now)
	_, err = tx.ExecContext(ctx, `INSERT INTO lend_loan (id, copy_id, item_id, direction, friend_id, started_on, due_on, due_soon_days, note, created_by, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, id, c.ID, c.ItemID, in.Direction, friendID, today.Format(dateLayout), nz(due), s.Defaults(ctx).DueSoonDays,
		nz(clean(in.Note, 500)), a.UserID, ts, ts)
	if err != nil {
		return nil, err
	}
	if err := record(ctx, tx, now, a, "loan", id, c.ItemID, "create", nil, map[string]any{"direction": in.Direction, "friend_id": friendID, "due_on": due}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

// copyToLend picks the copy to lend: the one given, or the item's first
// copy at home. Borrowed copies are not ours to lend on.
func (s *Service) copyToLend(ctx context.Context, tx *sql.Tx, in NewInput) (*catalog.CopyRef, error) {
	if in.CopyID != "" {
		c, err := s.Catalog.CopyRefTx(ctx, tx, in.CopyID)
		if err != nil {
			return nil, err
		}
		return c, lendable(ctx, tx, *c)
	}
	cs, err := s.Catalog.CopiesOfTx(ctx, tx, in.ItemID)
	if err != nil {
		return nil, err
	}
	if len(cs) == 0 {
		return nil, platform.NotFound("No such item.")
	}
	for _, c := range cs {
		if c.Status == catalog.StatusInLibrary {
			return &c, nil
		}
	}
	return nil, lendable(ctx, tx, cs[0])
}

func lendable(ctx context.Context, tx *sql.Tx, c catalog.CopyRef) error {
	switch c.Status {
	case catalog.StatusInLibrary:
		return nil
	case catalog.StatusLentOut:
		var name string
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(f.name,'') FROM lend_loan l JOIN lend_friend f ON f.id=l.friend_id WHERE l.copy_id=? AND l.returned_at IS NULL`, c.ID).Scan(&name)
		if name != "" {
			return platform.Invalid("on_loan", "This is lent to "+name+" now.")
		}
		return platform.Invalid("on_loan", "This is lent out now.")
	case catalog.StatusBorrowed:
		var name string
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(f.name,'') FROM lend_loan l JOIN lend_friend f ON f.id=l.friend_id WHERE l.copy_id=? AND l.returned_at IS NULL`, c.ID).Scan(&name)
		if name != "" {
			return platform.Invalid("not_ours", "This isn't yours: it's borrowed from "+name+".")
		}
		return platform.Invalid("not_ours", "This isn't yours: it's borrowed.")
	}
	return platform.Invalid("not_home", "This copy is no longer in the library.")
}

// copyBorrowed adds a borrowed copy to the item, or takes the borrowed copy
// given (one added as "borrowed" before it had a loan).
func (s *Service) copyBorrowed(ctx context.Context, tx *sql.Tx, a identity.Actor, in NewInput) (*catalog.CopyRef, error) {
	if in.CopyID != "" {
		c, err := s.Catalog.CopyRefTx(ctx, tx, in.CopyID)
		if err != nil {
			return nil, err
		}
		if c.Status != catalog.StatusBorrowed {
			return nil, platform.Invalid("not_borrowed", "This copy is not marked as borrowed.")
		}
		return c, nil
	}
	cs, err := s.Catalog.CopiesOfTx(ctx, tx, in.ItemID)
	if err != nil {
		return nil, err
	}
	// a borrowed copy without a loan yet (added with status "borrowed") is used first
	for _, c := range cs {
		if c.Status != catalog.StatusBorrowed {
			continue
		}
		var open int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM lend_loan WHERE copy_id=? AND returned_at IS NULL`, c.ID).Scan(&open); err != nil {
			return nil, err
		}
		if open == 0 {
			return &c, nil
		}
	}
	live, err := s.Catalog.IsLiveTx(ctx, tx, in.ItemID)
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, platform.NotFound("No such item.")
	}
	st := catalog.StatusBorrowed
	id, err := s.Catalog.AddCopyTx(ctx, tx, a, in.ItemID, catalog.CopyInput{Status: &st})
	if err != nil {
		return nil, err
	}
	return s.Catalog.CopyRefTx(ctx, tx, id)
}

// ReturnInput closes a loan (LEND-040, LEND-050).
type ReturnInput struct {
	Condition string `json:"condition"` // optional: poor, average, good, excellent, new
	IfVersion int    `json:"-"`
}

// Return marks a loan returned: a lent-out copy is back home; a borrowed
// copy went back to its owner and becomes former ("returned to owner").
func (s *Service) Return(ctx context.Context, a identity.Actor, id string, in ReturnInput) (*Loan, error) {
	l, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if l.State == StateReturned {
		return nil, platform.Invalid("returned", "This loan is already closed.")
	}
	if in.IfVersion != 0 && in.IfVersion != l.Version {
		return nil, platform.Invalid("changed", "Someone changed this loan meanwhile. Reload and try again.")
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ls := catalog.LoanStatus{From: catalog.StatusLentOut, To: catalog.StatusInLibrary, Condition: in.Condition, Op: "returned"}
	if l.Direction == In {
		ls = catalog.LoanStatus{From: catalog.StatusBorrowed, To: catalog.StatusFormer, Condition: in.Condition, FormerTo: l.FriendName, Op: "borrowed_back"}
	}
	if err := s.Catalog.SetLoanStatusTx(ctx, tx, a, now, l.CopyID, ls); err != nil {
		return nil, err
	}
	if err := s.close(ctx, tx, a, now, id, "returned", in.Condition); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

func (s *Service) close(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, id, reason, cond string) error {
	ts := storage.Now(now)
	res, err := tx.ExecContext(ctx, `UPDATE lend_loan SET returned_at=?, returned_by=?, return_condition=?, closed_reason=?, version=version+1, updated_at=?
		WHERE id=? AND returned_at IS NULL`, ts, a.UserID, nz(cond), reason, ts, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return platform.Invalid("returned", "This loan is already closed.")
	}
	var itemID string
	_ = tx.QueryRowContext(ctx, `SELECT item_id FROM lend_loan WHERE id=?`, id).Scan(&itemID)
	return record(ctx, tx, now, a, "loan", id, itemID, "close", nil, map[string]any{"reason": reason, "condition": cond})
}

// CopyLeft closes an open loan of a copy that left the library (a borrowed
// copy lost, or a record deleted as a mistake). It is the catalogue's
// CopyLeft hook and runs in the catalogue's transaction.
func (s *Service) CopyLeft(ctx context.Context, tx *sql.Tx, a identity.Actor, now time.Time, copyID, reason string) error {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM lend_loan WHERE copy_id=? AND returned_at IS NULL`, copyID).Scan(&id)
	if isNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.close(ctx, tx, a, now, id, reason, "")
}

// ExtendInput moves the return date (LEND-060): by "2w", "1m", "3m" from the
// current date (or today when there is none or it has passed), or to a date.
type ExtendInput struct {
	By   string `json:"by"`
	Date string `json:"date"`
}

// Extend moves the return date.
func (s *Service) Extend(ctx context.Context, a identity.Actor, id string, in ExtendInput) (*Loan, error) {
	l, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if l.State == StateReturned {
		return nil, platform.Invalid("returned", "This loan is already closed.")
	}
	var due string
	switch {
	case in.Date != "":
		due, err = s.dueFrom(ctx, in.Date, s.today())
	case slices.Contains([]string{"2w", "1m", "3m"}, in.By) || in.By == "":
		if in.By == "" {
			in.By = "2w"
		}
		from := s.today()
		if d, ok := parseDate(l.DueOn); ok && d.After(from) {
			from = d
		}
		due, err = s.dueFrom(ctx, in.By, from)
	default:
		return nil, platform.Invalid("bad_extend", "Extend by 2 weeks, 1 month, 3 months, or to a date.")
	}
	if err != nil {
		return nil, err
	}
	return s.update(ctx, a, l, "extend", `due_on=?`, due)
}

// Patch changes a loan's return date, reminder rule or note (LEND-060, LEND-080).
type Patch struct {
	Due         *string `json:"due"` // as in NewInput; "none" removes the date
	Reminders   *bool   `json:"reminders"`
	DueSoonDays *int    `json:"due_soon_days"`
	Note        *string `json:"note"`
}

// Update applies a patch.
func (s *Service) Update(ctx context.Context, a identity.Actor, id string, p Patch) (*Loan, error) {
	l, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if l.State == StateReturned {
		return nil, platform.Invalid("returned", "This loan is already closed.")
	}
	var sets []string
	var args []any
	if p.Due != nil {
		due, err := s.dueFrom(ctx, *p.Due, s.today())
		if *p.Due == "" {
			due, err = "", nil
		}
		if err != nil {
			return nil, err
		}
		sets, args = append(sets, "due_on=?"), append(args, nz(due))
	}
	if p.Reminders != nil {
		sets, args = append(sets, "reminders=?"), append(args, *p.Reminders)
	}
	if p.DueSoonDays != nil {
		if *p.DueSoonDays < 0 || *p.DueSoonDays > 30 {
			return nil, platform.Invalid("bad_days", "\"Due soon\" starts 0 to 30 days before the return date.")
		}
		sets, args = append(sets, "due_soon_days=?"), append(args, *p.DueSoonDays)
	}
	if p.Note != nil {
		sets, args = append(sets, "note=?"), append(args, nz(clean(*p.Note, 500)))
	}
	if len(sets) == 0 {
		return l, nil
	}
	return s.update(ctx, a, l, "update", strings.Join(sets, ", "), args...)
}

func (s *Service) update(ctx context.Context, a identity.Actor, l *Loan, op, set string, args ...any) (*Loan, error) {
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	args = append(args, storage.Now(now), l.ID)
	res, err := tx.ExecContext(ctx, `UPDATE lend_loan SET `+set+`, version=version+1, updated_at=? WHERE id=? AND returned_at IS NULL`, args...)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, platform.Invalid("returned", "This loan is already closed.")
	}
	if err := record(ctx, tx, now, a, "loan", l.ID, l.ItemID, op, map[string]any{"due_on": l.DueOn}, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, l.ID)
}

// Due is the "due soon / overdue" card of the apps (LEND-080).
type Due struct {
	DueSoon      []Notice `json:"due_soon"`
	Overdue      []Notice `json:"overdue"`
	OverdueCount int      `json:"overdue_count"`
}

// Notice is one line of the card, worded on the NAS.
type Notice struct {
	Loan
	Text string `json:"text"`
}

// DueNow computes the card. An account that cannot edit gets an empty one.
func (s *Service) DueNow(ctx context.Context, a identity.Actor) (*Due, error) {
	d := &Due{DueSoon: []Notice{}, Overdue: []Notice{}}
	if !a.CanEdit() {
		return d, nil
	}
	ls, err := s.List(ctx, a, Query{State: "due"})
	if err != nil {
		return nil, err
	}
	today := s.today()
	for _, l := range ls {
		n := Notice{Loan: l, Text: noticeText(l, today)}
		if l.State == StateOverdue {
			d.Overdue = append(d.Overdue, n)
		} else {
			d.DueSoon = append(d.DueSoon, n)
		}
	}
	d.OverdueCount = len(d.Overdue)
	return d, nil
}

// ForItem lists an item's loans, open first, for its page.
func (s *Service) ForItem(ctx context.Context, a identity.Actor, itemID string) ([]Loan, error) {
	if !a.CanEdit() {
		return nil, nil
	}
	return s.List(ctx, a, Query{ItemID: itemID, State: "all"})
}

// OpenForItem returns the item's open loans out, for "Returned by Anna?"
// after a scan (LEND-040).
func (s *Service) OpenForItem(ctx context.Context, a identity.Actor, itemID string) ([]Loan, error) {
	if !a.CanEdit() || itemID == "" {
		return nil, nil
	}
	return s.List(ctx, a, Query{ItemID: itemID})
}
