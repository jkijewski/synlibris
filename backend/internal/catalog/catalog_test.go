package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { c.t = c.t.Add(time.Second); return c.t }

type fixture struct {
	s                     *Service
	owner, anna, outsider identity.Actor
}

func setup(t *testing.T) *fixture {
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Ada", "password1")
	us, _ := ids.ListUsers(ctx)
	r1, n1 := "member", "Anna"
	anna, _ := ids.CreateUser(ctx, identity.UserInput{Role: &r1, Name: &n1})
	return &fixture{
		s:     &Service{DB: db, Clock: c},
		owner: identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Ada"},
		anna:  identity.Actor{UserID: anna.ID, Role: "member", Name: "Anna"},
		// an account that is neither owner nor member (there is none since
		// guests were withdrawn) may change nothing
		outsider: identity.Actor{UserID: "x", Role: "", Name: "Nobody"},
	}
}

func solaris() ItemInput {
	return ItemInput{Title: "Solaris", Contributors: []Contributor{{Name: "Stanisław Lem", Role: "author"}},
		Identifiers: []Identifier{{Kind: "isbn13", Value: "978-83-08-04903-8"}}, Notes: "signed copy", PublishedYear: 1961}
}

// spec: CAT-010
func TestItemWithTwoCopies(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	it, err := f.s.Create(ctx, f.owner, solaris())
	if err != nil {
		t.Fatal(err)
	}
	if !platform.ValidID(it.ID) || it.ID[14] != '7' {
		t.Error("id is not uuid v7")
	}
	it, _ = f.s.AddCopy(ctx, f.anna, it.ID, CopyInput{})
	if len(it.Copies) != 2 || it.Copies[0].Status != StatusInLibrary {
		t.Fatalf("copies: %+v", it.Copies)
	}
	l, _ := f.s.List(ctx, f.owner, ListQuery{})
	if len(l.Items) != 1 || l.Items[0].Copies != 2 {
		t.Fatalf("list: %+v", l.Items)
	}
}

// spec: CAT-030, FAM-040
func TestETagConflictAndHistory(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	it, _ := f.s.Create(ctx, f.owner, solaris())
	nt := "Solaris (wyd. 2)"
	if _, err := f.s.Update(ctx, f.anna, it.ID, it.Version, ItemPatch{Title: &nt}); err != nil {
		t.Fatal(err)
	}
	other := "Solaris!"
	_, err := f.s.Update(ctx, f.owner, it.ID, it.Version, ItemPatch{Title: &other})
	var pe *PreconditionError
	if !errors.As(err, &pe) || pe.ChangedBy != "Anna" || !errors.Is(err, platform.ErrPrecondition) {
		t.Fatalf("want precondition by Anna, got %v", err)
	}
	h, _ := audit.ForItem(ctx, f.s.DB.R, it.ID, 10)
	if h[0].Op != "update" || h[0].UserName != "Anna" || string(h[0].Old) != `{"title":"Solaris"}` {
		t.Fatalf("history: %+v", h[0])
	}
	// FAM-020: undo restores the old title
	it2, err := f.s.RestoreChange(ctx, f.owner, h[0].Seq)
	if err != nil || it2.Title != "Solaris" {
		t.Fatalf("restore: %v %v", err, it2)
	}
}

// spec: CAT-030, FAM-010
func TestSoftDeleteAndPermissions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	it, _ := f.s.Create(ctx, f.owner, solaris())
	if err := f.s.Delete(ctx, f.anna, it.ID); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("member deleted owner's record: %v", err)
	}
	nt := "x"
	if _, err := f.s.Update(ctx, f.outsider, it.ID, 0, ItemPatch{Title: &nt}); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("non-family account edited: %v", err)
	}
	if err := f.s.Delete(ctx, f.owner, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.anna, it.ID); !errors.Is(err, platform.ErrNotFound) {
		t.Error("deleted item visible")
	}
	l, _ := f.s.List(ctx, f.owner, ListQuery{Q: "solaris"})
	if len(l.Items) != 0 {
		t.Error("deleted item searchable")
	}
	if err := f.s.Restore(ctx, f.owner, it.ID); err != nil {
		t.Fatal(err)
	}
	l, _ = f.s.List(ctx, f.owner, ListQuery{Q: "solaris"})
	if len(l.Items) != 1 {
		t.Error("restored item not searchable")
	}
	mine, _ := f.s.Create(ctx, f.anna, ItemInput{Title: "Anna's"})
	if err := f.s.Delete(ctx, f.anna, mine.ID); err != nil {
		t.Errorf("member cannot delete own record: %v", err)
	}
}

// spec: CAT-040, CAT-050, ADD-040
func TestRemoveAsksWhyAndScanSaysYouHadThis(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	it, _ := f.s.Create(ctx, f.owner, solaris())
	o, _ := f.s.FindByCodes(ctx, f.owner, []string{"9788308049038"})
	if o == nil || o.State != "have" {
		t.Fatalf("ownership: %+v", o)
	}
	if _, err := f.s.RemoveCopy(ctx, f.anna, it.Copies[0].ID, RemoveInput{Reason: "bought"}); err == nil {
		t.Error("unknown reason accepted")
	}
	it, err := f.s.RemoveCopy(ctx, f.anna, it.Copies[0].ID, RemoveInput{Reason: "sold", Date: "2026-12-01"})
	if err != nil || it.Copies[0].Status != StatusFormer {
		t.Fatalf("remove: %v", err)
	}
	o, _ = f.s.FindByCodes(ctx, f.owner, []string{"9788308049038"})
	if o == nil || o.State != "had" || o.FormerReason != "sold" || o.FormerDate != "2026-12-01" {
		t.Fatalf("ownership after sale: %+v", o)
	}
	l, _ := f.s.List(ctx, f.owner, ListQuery{})
	if len(l.Items) != 0 {
		t.Error("former copy listed as in library")
	}
	l, _ = f.s.List(ctx, f.owner, ListQuery{Status: "former"})
	if len(l.Items) != 1 {
		t.Error("former copy not in Former view")
	}
}

// spec: CAT-070 (never-expose items are hidden only from shared lists; the
// family sees them, with notes and everyone's marks)
func TestNeverExposeSeenByFamily(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	in := solaris()
	in.NeverExpose = true
	in.Notes = "signed"
	secret, _ := f.s.Create(ctx, f.owner, in)
	f.s.SetMarks(ctx, f.owner, secret.ID, Marks{Rating: 5})
	l, _ := f.s.List(ctx, f.anna, ListQuery{Q: "Solaris"})
	if len(l.Items) != 1 {
		t.Error("member does not find never-expose item")
	}
	g, err := f.s.Get(ctx, f.anna, secret.ID)
	if err != nil || g.Notes != "signed" || len(g.OtherMarks) != 1 {
		t.Fatalf("member view: %v %+v", err, g)
	}
	if o, _ := f.s.FindByCodes(ctx, f.anna, []string{"9788308049038"}); o == nil {
		t.Error("scan does not find never-expose item")
	}
}

// spec: CAT-130
func TestMarksPerUser(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	it, _ := f.s.Create(ctx, f.owner, solaris())
	f.s.SetMarks(ctx, f.anna, it.ID, Marks{Rating: 5, Status: "read"})
	f.s.SetMarks(ctx, f.owner, it.ID, Marks{Favourite: true})
	got, _ := f.s.Get(ctx, f.owner, it.ID)
	if got.MyMarks == nil || !got.MyMarks.Favourite || len(got.OtherMarks) != 1 || got.OtherMarks[0].Rating != 5 || got.OtherMarks[0].UserName != "Anna" {
		t.Fatalf("marks: %+v %+v", got.MyMarks, got.OtherMarks)
	}
	if _, err := f.s.SetMarks(ctx, f.outsider, it.ID, Marks{Rating: 1}); err == nil {
		t.Error("non-family account stored marks")
	}
}

// spec: SRCH-040, SRCH-050
func TestSortAndPaging(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, title := range []string{"The Hobbit", "Łódź nocą", "Anna Karenina", "Zamek", "Lalka"} {
		f.s.Create(ctx, f.owner, ItemInput{Title: title})
	}
	l, _ := f.s.List(ctx, f.owner, ListQuery{Sort: "title", Limit: 2})
	if len(l.Items) != 2 || l.Items[0].Title != "Anna Karenina" || l.Items[1].Title != "The Hobbit" || l.NextCursor == "" {
		t.Fatalf("page 1: %+v", l)
	}
	l, _ = f.s.List(ctx, f.owner, ListQuery{Sort: "title", Limit: 2, Cursor: l.NextCursor})
	if l.Items[0].Title != "Lalka" || l.Items[1].Title != "Łódź nocą" {
		t.Fatalf("page 2: %+v", l.Items)
	}
}
