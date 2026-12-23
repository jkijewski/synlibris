package platform

import "testing"

func TestSheetText(t *testing.T) { // EXP-040, IMP-010
	for in, want := range map[string]string{
		`=HYPERLINK("https://x","y")`: `'=HYPERLINK("https://x","y")`,
		"+1+cmd":                      "'+1+cmd",
		"@SUM(A1)":                    "'@SUM(A1)",
		"-30-":                        "'-30-",
		"\t=1+1":                      "'\t=1+1",
		"'=1+1":                       "''=1+1",
		"-12.50":                      "-12.50",
		"+48123456789":                "+48123456789",
		"-":                           "-",
		"'Tis":                        "'Tis",
		"Lalka":                       "Lalka",
		"":                            "",
	} {
		got := SheetText(in)
		if got != want {
			t.Errorf("SheetText(%q) = %q, want %q", in, got, want)
		}
		if back := SheetTextBack(got); back != in {
			t.Errorf("SheetTextBack(%q) = %q, want %q", got, back, in)
		}
	}
}
