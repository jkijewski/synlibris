package catalog

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

func ptr[T any](v T) *T { return &v }

// spec: CAT-080
func TestLocationsAreFlatLabels(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if l, _ := f.s.Locations(ctx, f.owner); len(l) != 0 {
		t.Fatal("a new library has no places, so no screen shows a location field")
	}
	it, err := f.s.Create(ctx, f.anna, ItemInput{Title: "Solaris", Copy: &CopyInput{Location: ptr("B3")}})
	if err != nil {
		t.Fatal(err)
	}
	if it.Copies[0].Location != "B3" {
		t.Fatalf("typing a new place when saving creates it: %+v", it.Copies[0])
	}
	// the same label in other letters is the same place
	it2, _ := f.s.Create(ctx, f.owner, ItemInput{Title: "Eden", Copy: &CopyInput{Location: ptr("  b3 ")}})
	if it2.Copies[0].LocationID != it.Copies[0].LocationID {
		t.Error("b3 and B3 are one place")
	}
	l, _ := f.s.Locations(ctx, f.owner)
	if len(l) != 1 || l[0].Copies != 2 {
		t.Fatalf("places: %+v", l)
	}
	if err := f.s.DeleteLocation(ctx, f.owner, l[0].ID); !errors.Is(err, platform.ErrConflict) {
		t.Errorf("a place in use is not deleted: %v", err)
	}
	// rename into an existing label merges
	k, _ := f.s.CreateLocation(ctx, f.owner, "Kitchen")
	m, err := f.s.RenameLocation(ctx, f.owner, k.ID, "B3")
	if err != nil || m.ID != l[0].ID || m.Copies != 2 {
		t.Fatalf("merge: %+v %v", m, err)
	}
	// Move puts every copy that is not former on the place
	got, err := f.s.Move(ctx, f.owner, it.ID, MoveInput{Location: "Living room"})
	if err != nil || got.Copies[0].Location != "Living room" {
		t.Fatalf("move: %v", err)
	}
	// clearing the place
	got, err = f.s.UpdateCopy(ctx, f.owner, it2.Copies[0].ID, 0, CopyInput{Location: ptr("")})
	if err != nil || got.Copies[0].Location != "" {
		t.Fatalf("clear: %v %+v", err, got.Copies)
	}
	if err := f.s.DeleteLocation(ctx, f.owner, l[0].ID); err != nil {
		t.Errorf("an empty place can be deleted: %v", err)
	}
	if _, err := f.s.CreateLocation(ctx, f.outsider, "X"); !errors.Is(err, platform.ErrForbidden) {
		t.Error("only family members add places")
	}
}

// spec: CAT-080, CAT-120
func TestListByPlaceAndValueSum(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a, _ := f.s.Create(ctx, f.owner, ItemInput{Title: "A", Copy: &CopyInput{Location: ptr("B3"), CurrentValue: ptr(100.0)}})
	f.s.Create(ctx, f.owner, ItemInput{Title: "B", Copy: &CopyInput{CurrentValue: ptr(20.0)}})
	f.s.Create(ctx, f.owner, ItemInput{Title: "C"})
	r, err := f.s.List(ctx, f.owner, ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if v := r.Value; v == nil || v.Copies != 3 || v.WithValue != 2 || v.Total != 120 {
		t.Fatalf("given 3 copies of which 2 have a value, the sum is of those 2: %+v", r.Value)
	}
	r, _ = f.s.List(ctx, f.owner, ListQuery{Location: a.Copies[0].LocationID})
	if len(r.Items) != 1 || r.Items[0].Title != "A" || r.Value.Total != 100 {
		t.Fatalf("place filter: %+v %+v", r.Items, r.Value)
	}
	r, _ = f.s.List(ctx, f.owner, ListQuery{Location: "none"})
	if len(r.Items) != 2 {
		t.Fatalf("no place: %+v", r.Items)
	}
	// values are optional and can be cleared
	it, err := f.s.UpdateCopy(ctx, f.owner, a.Copies[0].ID, 0, CopyInput{PurchasePrice: ptr(39.9), PurchaseDate: ptr("2024-05"), Condition: ptr("good")})
	if err != nil || *it.Copies[0].PurchasePrice != 39.9 || it.Copies[0].PurchaseDate != "2024-05" || it.Copies[0].CurrentValue == nil {
		t.Fatalf("edit: %v %+v", err, it.Copies[0])
	}
	it, _ = f.s.UpdateCopy(ctx, f.owner, a.Copies[0].ID, 0, CopyInput{Clear: []string{"current_value", "condition"}})
	if it.Copies[0].CurrentValue != nil || it.Copies[0].Condition != "" || it.Copies[0].PurchasePrice == nil {
		t.Fatalf("clear: %+v", it.Copies[0])
	}
	if _, err := f.s.UpdateCopy(ctx, f.owner, a.Copies[0].ID, 0, CopyInput{CurrentValue: ptr(-1.0)}); err == nil {
		t.Error("a negative value is refused")
	}
	if _, err := f.s.UpdateCopy(ctx, f.owner, a.Copies[0].ID, 0, CopyInput{PurchaseDate: ptr("yesterday")}); err == nil {
		t.Error("a date that is not a date is refused")
	}
}

func TestVolumeNumber(t *testing.T) {
	for in, want := range map[string]int{"3": 3, "vol. 3": 3, "t. 12": 12, "III": 3, "xiv": 14, "3.": 3, "Tom 2": 2, "2a": 0, "II/1": 0, "": 0, "0": 0} {
		if got, _ := VolumeNumber(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
	if got := Ranges([]int{1, 2, 3, 5, 7, 8}); got != "1–3, 5, 7, 8" {
		t.Errorf("ranges: %q", got)
	}
}

// spec: CAT-100
func TestSeriesWithMissingVolumes(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	v1, _ := f.s.Create(ctx, f.owner, ItemInput{Title: "Ostatnie życzenie", SeriesName: "Wiedźmin", SeriesNumber: "1"})
	f.s.Create(ctx, f.owner, ItemInput{Title: "Krew elfów", SeriesName: "wiedzmin", SeriesNumber: "III"})
	f.s.Create(ctx, f.owner, ItemInput{Title: "Extra", SeriesName: "Wiedźmin", SeriesNumber: "2a"})
	f.s.Create(ctx, f.owner, ItemInput{Title: "Other", SeriesName: "Kanon"})
	l, err := f.s.SeriesList(ctx, f.owner)
	if err != nil || len(l) != 2 {
		t.Fatalf("series: %+v %v", l, err)
	}
	w := l[1]
	if w.Name != "Wiedźmin" || !reflect.DeepEqual(w.Owned, []int{1, 3}) || !reflect.DeepEqual(w.Missing, []int{2}) || len(w.Volumes) != 3 {
		t.Fatalf("given volumes 1 and 3, volume 2 is missing: %+v", w)
	}
	if w.Volumes[2].N != 0 || w.Volumes[2].Number != "2a" {
		t.Errorf("2a is shown but not checked: %+v", w.Volumes)
	}
	sr, err := f.s.UpdateSeries(ctx, f.owner, SeriesUpdate{Name: "WIEDZMIN", Total: ptr(5)})
	if err != nil || sr.Total != 5 || !reflect.DeepEqual(sr.MissingAfter, []int{4, 5}) || sr.AfterText != "4, 5" {
		t.Fatalf("total: %+v %v", sr, err)
	}
	sr, err = f.s.UpdateSeries(ctx, f.owner, SeriesUpdate{Name: "wiedzmin", NewName: "Saga o wiedźminie"})
	if err != nil || sr.Name != "Saga o wiedźminie" || sr.Total != 5 || len(sr.Volumes) != 3 {
		t.Fatalf("rename merges spellings and keeps the total: %+v %v", sr, err)
	}
	it, _ := f.s.Get(ctx, f.owner, v1.ID)
	if it.SeriesName != "Saga o wiedźminie" || it.Series == nil || len(it.Series.Volumes) != 3 {
		t.Fatalf("item page shows the other volumes: %+v", it.Series)
	}
	r, _ := f.s.List(ctx, f.owner, ListQuery{Series: "saga o wiedzminie"})
	if len(r.Items) != 3 {
		t.Fatalf("series filter: %d", len(r.Items))
	}
	d, _ := f.s.DumpTx(ctx, f.s.DB.R)
	if len(d.Series) != 1 {
		t.Errorf("the total is exported: %+v", d.Series)
	}
}

// spec: CAT-110
func TestBoxPartsAreSearchable(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, err := f.s.Create(ctx, f.owner, ItemInput{MediaType: "box", Title: "The Lord of the Rings trilogy",
		Extra: []byte(`{"parts":[{"title":"The Fellowship of the Ring"},{"title":"The Two Towers","people":"Peter Jackson"},{"title":"The Return of the King"}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := f.s.List(ctx, f.owner, ListQuery{Q: "two towers"})
	if len(r.Items) != 1 || r.Items[0].Copies != 1 {
		t.Fatalf("a part's title finds the box, counted as one copy: %+v", r.Items)
	}
}
