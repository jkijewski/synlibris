package wish

import (
	"context"
	"errors"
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
	ctx        context.Context
	owner, ola identity.Actor
	cat        *catalog.Service
	s          *Service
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
	name, role := "Ola", "member"
	m, err := ids.CreateUser(ctx, identity.UserInput{Name: &name, Role: &role})
	if err != nil {
		t.Fatal(err)
	}
	us, _ := ids.ListUsers(ctx)
	f := &fixture{ctx: ctx, ola: identity.Actor{UserID: m.ID, Role: "member", Name: "Ola", DeviceID: "d1"}}
	for _, u := range us {
		if u.Role == identity.RoleOwner {
			f.owner = identity.Actor{UserID: u.ID, Role: identity.RoleOwner, Name: u.Name}
		}
	}
	f.cat = &catalog.Service{DB: db, Clock: c}
	f.s = &Service{DB: db, Clock: c, Catalog: f.cat, Settings: &settings.Store{DB: db}}
	f.cat.CopyAdded = f.s.CopyAdded
	return f
}

func book(title string, codes ...catalog.Identifier) catalog.ItemInput {
	return catalog.ItemInput{MediaType: "book", Title: title, Identifiers: codes,
		Contributors: []catalog.Contributor{{Name: "Stanisław Lem", Role: "author"}}}
}

var solarisISBN13 = catalog.Identifier{Kind: "isbn13", Value: "9788308049419"}

// spec: WISH-010 — a wishlist is private: nobody else sees an entry, not even the owner.
func TestWishlistIsPrivate(t *testing.T) {
	f := setup(t)
	e, err := f.s.Add(f.ctx, f.ola, Input{Item: book("Solaris", solarisISBN13), Note: "the 2021 edition"})
	if err != nil {
		t.Fatal(err)
	}
	if e.Priority != 2 || e.Note != "the 2021 edition" || e.People == "" {
		t.Fatalf("entry %+v", e)
	}
	if _, err := f.s.Get(f.ctx, f.owner, e.ID); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("owner read Ola's wish: %v", err)
	}
	if l, _ := f.s.List(f.ctx, f.owner, false); len(l) != 0 {
		t.Fatalf("owner's list shows %d entries", len(l))
	}
	if _, err := f.s.Close(f.ctx, f.owner, e.ID, Removed); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("owner closed Ola's wish: %v", err)
	}
}

// spec: WISH-010 — the same edition twice is refused, also when written as ISBN-10.
func TestSameEditionTwiceRefused(t *testing.T) {
	f := setup(t)
	if _, err := f.s.Add(f.ctx, f.ola, Input{Item: book("Solaris", solarisISBN13)}); err != nil {
		t.Fatal(err)
	}
	_, err := f.s.Add(f.ctx, f.ola, Input{Item: book("Solaris", catalog.Identifier{Kind: "isbn10", Value: "8308049419"})})
	if !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("second Solaris: %v", err)
	}
	// someone else may wish for the same edition
	if _, err := f.s.Add(f.ctx, f.owner, Input{Item: book("Solaris", solarisISBN13)}); err != nil {
		t.Fatal(err)
	}
}

func TestBadInputRefused(t *testing.T) {
	f := setup(t)
	for name, in := range map[string]Input{
		"no title":     {Item: catalog.ItemInput{Title: "  "}},
		"bad media":    {Item: catalog.ItemInput{Title: "x", MediaType: "scroll"}},
		"bad priority": {Item: catalog.ItemInput{Title: "x"}, Priority: 9},
	} {
		if _, err := f.s.Add(f.ctx, f.ola, in); !errors.Is(err, platform.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// spec: WISH-040 — close and restore with one tap; restore is refused when the
// same edition is on the list again meanwhile.
func TestCloseAndRestore(t *testing.T) {
	f := setup(t)
	e, _ := f.s.Add(f.ctx, f.ola, Input{Item: book("Solaris", solarisISBN13)})
	if c, err := f.s.Close(f.ctx, f.ola, e.ID, Removed); err != nil || c.ClosedReason != Removed {
		t.Fatalf("close: %+v %v", c, err)
	}
	if open, _ := f.s.List(f.ctx, f.ola, false); len(open) != 0 {
		t.Fatalf("open list: %d", len(open))
	}
	again, err := f.s.Add(f.ctx, f.ola, Input{Item: book("Solaris", solarisISBN13)})
	if err != nil {
		t.Fatalf("add after removal: %v", err)
	}
	if _, err := f.s.Restore(f.ctx, f.ola, e.ID); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("restore over an open twin: %v", err)
	}
	f.s.Close(f.ctx, f.ola, again.ID, Got)
	if r, err := f.s.Restore(f.ctx, f.ola, e.ID); err != nil || r.ClosedAt != "" {
		t.Fatalf("restore: %+v %v", r, err)
	}
	if _, err := f.s.Close(f.ctx, f.ola, e.ID, "lost"); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("bad reason: %v", err)
	}
}

// spec: WISH-050 — adding the edition to the library closes only the adder's
// own entry; other people's entries stay open and show "in library".
func TestCopyAddedClosesOnlyTheAddersEntry(t *testing.T) {
	f := setup(t)
	mine, _ := f.s.Add(f.ctx, f.ola, Input{Item: book("Solaris", solarisISBN13)})
	theirs, _ := f.s.Add(f.ctx, f.owner, Input{Item: book("Solaris", solarisISBN13)})
	it, err := f.cat.Create(f.ctx, f.ola, book("Solaris", solarisISBN13))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := f.s.Get(f.ctx, f.ola, mine.ID)
	if m.ClosedReason != Got || m.ClosedItemID != it.ID {
		t.Fatalf("Ola's entry: %+v", m)
	}
	o, _ := f.s.Get(f.ctx, f.owner, theirs.ID)
	if o.ClosedAt != "" || !o.InLibrary {
		t.Fatalf("owner's entry: %+v", o)
	}
}

// spec: WISH-040 — Record gives back the catalogue record to add it to the library.
func TestRecordRoundTrip(t *testing.T) {
	f := setup(t)
	e, _ := f.s.Add(f.ctx, f.ola, Input{Item: book("Solaris", solarisISBN13)})
	in, err := f.s.Record(f.ctx, f.ola, e.ID)
	if err != nil || in.Title != "Solaris" || len(in.Identifiers) != 1 {
		t.Fatalf("record %+v %v", in, err)
	}
	if _, err := f.s.Record(f.ctx, f.owner, e.ID); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("owner read Ola's record: %v", err)
	}
}
