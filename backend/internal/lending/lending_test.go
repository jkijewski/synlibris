package lending

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/settings"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

type fixture struct {
	ctx    context.Context
	c      *clock
	owner  identity.Actor
	member identity.Actor
	cat    *catalog.Service
	s      *Service
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	if err := ids.SetOwner(ctx, "Ada", "password1"); err != nil {
		t.Fatal(err)
	}
	ola, member := "Ola", "member"
	m, err := ids.CreateUser(ctx, identity.UserInput{Name: &ola, Role: &member})
	if err != nil {
		t.Fatal(err)
	}
	us, _ := ids.ListUsers(ctx)
	var owner identity.Actor
	for _, u := range us {
		if u.Role == "owner" {
			owner = identity.Actor{UserID: u.ID, Role: "owner", Name: u.Name}
		}
	}
	f := &fixture{ctx: ctx, c: c, owner: owner, member: identity.Actor{UserID: m.ID, Role: "member", Name: "Ola", DeviceID: "d1"},
		cat: &catalog.Service{DB: db, Clock: c}}
	f.s = &Service{DB: db, Clock: c, Catalog: f.cat, Settings: &settings.Store{DB: db}, Loc: time.UTC}
	f.cat.CopyLeft = f.s.CopyLeft
	return f
}

func (f *fixture) item(t *testing.T, title string) *catalog.Item {
	t.Helper()
	it, err := f.cat.Create(f.ctx, f.owner, catalog.ItemInput{MediaType: "book", Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func (f *fixture) friend(t *testing.T, name string) *Friend {
	t.Helper()
	fr, err := f.s.CreateFriend(f.ctx, f.owner, FriendInput{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	return fr
}

func (f *fixture) status(t *testing.T, itemID string) string {
	t.Helper()
	it, err := f.cat.Get(f.ctx, f.owner, itemID)
	if err != nil {
		t.Fatal(err)
	}
	var st []string
	for _, c := range it.Copies {
		st = append(st, c.Status)
	}
	return strings.Join(st, ",")
}

func code(err error) string {
	var pe *platform.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// LEND-030 acceptance: Lend → Anna → 1 month: lent out, due a month ahead, lent by the user.
func TestLendAndReturn(t *testing.T) {
	f := setup(t)
	it := f.item(t, "Solaris")
	anna := f.friend(t, "Anna K.")
	l, err := f.s.Create(f.ctx, f.member, NewInput{Direction: Out, ItemID: it.ID, FriendID: anna.ID, Due: "1m"})
	if err != nil {
		t.Fatal(err)
	}
	if l.DueOn != "2027-01-15" || l.CreatedBy != "Ola" || !l.CreatedByMe || l.State != StateOpen || l.Title != "Solaris" {
		t.Fatalf("loan %+v", l)
	}
	if st := f.status(t, it.ID); st != catalog.StatusLentOut {
		t.Fatalf("status %s", st)
	}
	// lending it again fails, with the friend's name
	if _, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it.ID, FriendID: anna.ID}); code(err) != "on_loan" || !strings.Contains(err.Error(), "Anna K.") {
		t.Fatalf("second lend: %v", err)
	}
	// the owner returns the member's loan (any family member may, LEND-040)
	r, err := f.s.Return(f.ctx, f.owner, l.ID, ReturnInput{Condition: "good"})
	if err != nil {
		t.Fatal(err)
	}
	if r.State != StateReturned || r.ReturnedBy != "Ada" || r.ReturnCond != "good" {
		t.Fatalf("returned %+v", r)
	}
	if st := f.status(t, it.ID); st != catalog.StatusInLibrary {
		t.Fatalf("status after return %s", st)
	}
	if _, err := f.s.Return(f.ctx, f.owner, l.ID, ReturnInput{}); code(err) != "returned" {
		t.Fatalf("double return: %v", err)
	}
}

func TestDefaultPeriodAndNewFriend(t *testing.T) {
	f := setup(t)
	it := f.item(t, "Dune")
	name := "Tomek from work"
	l, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it.ID, Friend: &FriendInput{Name: &name}})
	if err != nil {
		t.Fatal(err)
	}
	if l.DueOn != "2027-01-15" || l.FriendName != name {
		t.Fatalf("default 1 month: %+v", l)
	}
	if _, err := f.s.Settings.Put(f.ctx, "lending", []byte(`{"default_period":"2w","due_soon_days":3}`)); err != nil {
		t.Fatal(err)
	}
	it2 := f.item(t, "Lalka")
	l2, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it2.ID, FriendID: l.FriendID})
	if err != nil || l2.DueOn != "2026-12-29" {
		t.Fatalf("2 weeks: %+v %v", l2, err)
	}
	if _, err := f.s.Settings.Put(f.ctx, "lending", []byte(`{"default_period":"none","due_soon_days":3}`)); code(err) != "bad_period" {
		t.Fatalf("none is not a default: %v", err)
	}
	it3 := f.item(t, "Ferdydurke")
	l3, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it3.ID, FriendID: l.FriendID, Due: "none"})
	if err != nil || l3.DueOn != "" || l3.DaysLeft != nil {
		t.Fatalf("no date: %+v %v", l3, err)
	}
	if _, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it3.ID, FriendID: l.FriendID, Due: "2026-12-01"}); code(err) != "due_in_past" {
		t.Fatalf("past date: %v", err)
	}
}

// LEND-050: borrowed in, never lent on, given back = former.
func TestBorrow(t *testing.T) {
	f := setup(t)
	it := f.item(t, "Dune")
	piotr := f.friend(t, "Piotr")
	l, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: In, ItemID: it.ID, FriendID: piotr.ID, Due: "2w"})
	if err != nil {
		t.Fatal(err)
	}
	// the item had an own copy (Create adds one); now also a borrowed one
	if st := f.status(t, it.ID); st != "in_library,borrowed" {
		t.Fatalf("copies %s", st)
	}
	// a borrowed-only item cannot be lent on
	it2 := f.item(t, "Diuna 2")
	own, _ := f.cat.Get(f.ctx, f.owner, it2.ID)
	f.cat.RemoveCopy(f.ctx, f.owner, own.Copies[0].ID, catalog.RemoveInput{Reason: "delete_record"})
	if _, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: In, ItemID: it2.ID, FriendID: piotr.ID}); err != nil {
		t.Fatal(err)
	}
	anna := f.friend(t, "Anna")
	if _, err := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it2.ID, FriendID: anna.ID}); code(err) != "not_ours" || !strings.Contains(err.Error(), "Piotr") {
		t.Fatalf("lend on: %v", err)
	}
	if _, err := f.s.Return(f.ctx, f.owner, l.ID, ReturnInput{}); err != nil {
		t.Fatal(err)
	}
	got, _ := f.cat.Get(f.ctx, f.owner, it.ID)
	b := got.Copies[1]
	if b.Status != catalog.StatusFormer || b.FormerReason != "returned_to_owner" || b.FormerTo != "Piotr" {
		t.Fatalf("given back %+v", b)
	}
}

func TestBorrowedCopyRemovedClosesLoan(t *testing.T) {
	f := setup(t)
	it := f.item(t, "Dune")
	piotr := f.friend(t, "Piotr")
	l, _ := f.s.Create(f.ctx, f.owner, NewInput{Direction: In, ItemID: it.ID, FriendID: piotr.ID})
	if _, err := f.cat.RemoveCopy(f.ctx, f.owner, l.CopyID, catalog.RemoveInput{Reason: "lost"}); err != nil {
		t.Fatal(err)
	}
	got, _ := f.s.Get(f.ctx, f.owner, l.ID)
	if got.State != StateReturned || got.ClosedReason != "lost" {
		t.Fatalf("%+v", got)
	}
}

// LEND-080: due soon 3 days before, then overdue; worded on the NAS.
func TestDueCard(t *testing.T) {
	f := setup(t)
	anna := f.friend(t, "Anna")
	s1, s2 := f.item(t, "Solaris"), f.item(t, "Dune")
	l1, _ := f.s.Create(f.ctx, f.member, NewInput{Direction: Out, ItemID: s1.ID, FriendID: anna.ID, Due: "2026-12-16"})
	l2, _ := f.s.Create(f.ctx, f.owner, NewInput{Direction: In, ItemID: s2.ID, FriendID: anna.ID, Due: "2026-12-20"})
	d, err := f.s.DueNow(f.ctx, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.DueSoon) != 1 || d.DueSoon[0].Text != "Anna should return Solaris tomorrow · lent by Ola" || len(d.Overdue) != 0 {
		t.Fatalf("%+v", d)
	}
	f.c.t = f.c.t.AddDate(0, 0, 10) // 25 December
	d, _ = f.s.DueNow(f.ctx, f.member)
	if d.OverdueCount != 2 || d.Overdue[0].ID != l1.ID || d.Overdue[0].Text != "Solaris (lent to Anna) is 9 days overdue" ||
		d.Overdue[1].Text != "Dune from Anna is 5 days overdue · borrowed by Ada" {
		t.Fatalf("%+v", d.Overdue)
	}
	// reminders off for one loan
	off := false
	if _, err := f.s.Update(f.ctx, f.owner, l2.ID, Patch{Reminders: &off}); err != nil {
		t.Fatal(err)
	}
	d, _ = f.s.DueNow(f.ctx, f.owner)
	if d.OverdueCount != 1 {
		t.Fatalf("reminders off: %+v", d)
	}
	// extend by 2 weeks from today when the date has passed
	e, err := f.s.Extend(f.ctx, f.owner, l1.ID, ExtendInput{By: "2w"})
	if err != nil || e.DueOn != "2027-01-08" || e.State != StateOpen {
		t.Fatalf("extend %+v %v", e, err)
	}
	// an account that is not family sees nothing
	if d, _ := f.s.DueNow(f.ctx, identity.Actor{Role: ""}); len(d.Overdue)+len(d.DueSoon) != 0 {
		t.Fatal("non-family account sees loans")
	}
}

// LEND-090: polite English text with the friend's contact as plain text.
func TestTexts(t *testing.T) {
	f := setup(t)
	name, phone, email := "Anna K.", "+48 600 100 200", "anna@example.com"
	anna, err := f.s.CreateFriend(f.ctx, f.owner, FriendInput{Name: &name, Phone: &phone, Email: &email})
	if err != nil {
		t.Fatal(err)
	}
	it := f.item(t, "Solaris")
	l, _ := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it.ID, FriendID: anna.ID, Due: "2027-01-15"})
	m, err := f.s.Text(f.ctx, f.owner, l.ID, "lend")
	if err != nil || m.Text != "Hi Anna, enjoy Solaris! Please bring it back by 15 January 2027. – Ada" || m.Phone != phone || !strings.HasPrefix(m.Mailto, "mailto:anna@example.com?") {
		t.Fatalf("%+v %v", m, err)
	}
	m, _ = f.s.Text(f.ctx, f.member, l.ID, "remind")
	if !strings.Contains(m.Text, "– Ola") || m.Mailto != "" {
		t.Fatalf("phone gets no mailto: %+v", m)
	}
	got, _ := f.s.Get(f.ctx, f.owner, l.ID)
	if got.LastRemindedAt == "" {
		t.Fatal("reminder not recorded")
	}
}

// LEND-010 and LEND-020: suggestions first, deletion keeps history.
func TestFriends(t *testing.T) {
	f := setup(t)
	f.friend(t, "Anna K.")
	f.friend(t, "Hanna")
	f.friend(t, "Piotr Annański")
	l, _ := f.s.Friends(f.ctx, f.member, "ann", 0)
	if len(l) != 2 || l[0].Name != "Anna K." || l[1].Name != "Piotr Annański" {
		t.Fatalf("suggest %+v", l)
	}
	bad := "not an email"
	if _, err := f.s.CreateFriend(f.ctx, f.owner, FriendInput{Name: &bad, Email: &bad}); code(err) != "bad_email" {
		t.Fatalf("email: %v", err)
	}
	empty := " "
	if _, err := f.s.CreateFriend(f.ctx, f.owner, FriendInput{Name: &empty}); code(err) != "name_required" {
		t.Fatalf("name: %v", err)
	}
	it := f.item(t, "Solaris")
	l2, _ := f.s.Friends(f.ctx, f.owner, "", 0)
	anna := l2[0]
	loan, _ := f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it.ID, FriendID: anna.ID})
	if err := f.s.DeleteFriend(f.ctx, f.owner, anna.ID); code(err) != "open_loans" {
		t.Fatalf("delete with loan: %v", err)
	}
	p, _ := f.s.Page(f.ctx, f.owner, anna.ID)
	if len(p.HasOut) != 1 || len(p.WeHave) != 0 {
		t.Fatalf("page %+v", p)
	}
	f.s.Return(f.ctx, f.owner, loan.ID, ReturnInput{})
	if err := f.s.DeleteFriend(f.ctx, f.owner, anna.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := f.s.Get(f.ctx, f.owner, loan.ID)
	if got.FriendName != DeletedName {
		t.Fatalf("history name %q", got.FriendName)
	}
	if l, _ := f.s.Friends(f.ctx, f.owner, "", 0); len(l) != 2 {
		t.Fatalf("deleted still listed: %+v", l)
	}
}

func TestDeletedItemHidden(t *testing.T) {
	f := setup(t)
	anna := f.friend(t, "Anna")
	it := f.item(t, "Solaris")
	f.s.Create(f.ctx, f.owner, NewInput{Direction: Out, ItemID: it.ID, FriendID: anna.ID})
	f.cat.Delete(f.ctx, f.owner, it.ID)
	if l, _ := f.s.List(f.ctx, f.owner, Query{}); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	f.cat.Restore(f.ctx, f.owner, it.ID)
	if l, _ := f.s.List(f.ctx, f.owner, Query{}); len(l) != 1 {
		t.Fatalf("restored %+v", l)
	}
}
