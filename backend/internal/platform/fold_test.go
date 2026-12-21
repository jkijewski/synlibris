package platform

import "testing"

// spec: SRCH-020
func TestFold(t *testing.T) {
	cases := map[string]string{
		"Łódź": "lodz", "LODZ": "lodz", "Władca Pierścieni": "wladca pierscieni",
		"Wiedźmin": "wiedzmin", "Straße": "strasse", "Ørsted": "orsted", "Crème": "creme",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

// spec: SRCH-040
func TestSortKey(t *testing.T) {
	if SortKey("The Hobbit") != "hobbit" {
		t.Error(SortKey("The Hobbit"))
	}
	if SortKey("Łódź nocą") != "lodz noca" {
		t.Error(SortKey("Łódź nocą"))
	}
}

func TestNewID(t *testing.T) {
	a, b := NewID(), NewID()
	if !ValidID(a) || a == b || a[14] != '7' {
		t.Fatalf("bad ids %s %s", a, b)
	}
	if a > b {
		t.Fatalf("ids not ordered: %s > %s", a, b)
	}
}
