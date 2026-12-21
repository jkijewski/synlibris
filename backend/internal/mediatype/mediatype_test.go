package mediatype

import (
	"slices"
	"testing"
)

func TestRegistry(t *testing.T) {
	want := []string{"book", "comic", "periodical", "cd", "vinyl", "cassette", "vhs", "vcd", "dvd", "bluray", "box", "game", "other"}
	var got []string
	for _, x := range All() {
		got = append(got, x.Name)
		if !slices.ContainsFunc(Families(), func(f FamilyInfo) bool { return f.Name == x.Family }) {
			t.Errorf("%s: family %q not registered", x.Name, x.Family)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("types = %v, want %v (CAT-020)", got, want)
	}
	if FamilyOf("vinyl") != Music || FamilyOf("bluray") != Film || FamilyOf("comic") != Book || FamilyOf("nope") != "" {
		t.Error("FamilyOf")
	}
	if !slices.Equal(Of(Music), []string{"cd", "vinyl", "cassette"}) {
		t.Errorf("Of(Music) = %v", Of(Music))
	}
	if Valid("lp") || !Valid("dvd") {
		t.Error("Valid")
	}
}
