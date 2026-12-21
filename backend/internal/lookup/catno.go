package lookup

import (
	"regexp"
	"strings"
)

// reSpeedPrefix: a speed or size printed before a label prefix on old
// records ("33SX 1626", "45-EP 123"), not part of the number (ADD-140).
var reSpeedPrefix = regexp.MustCompile(`^(?:33|45|78)[ -]?([A-Za-z])`)

// CatNoVariants returns the spellings of a catalogue number to try, as
// typed first (ADD-140): `LPP 003`, `LPP-003`, `LPP003`, and without a speed
// prefix such as `33` in `33SX 1626`. At most 4.
func CatNoVariants(catno string) []string {
	catno = strings.Join(strings.Fields(catno), " ")
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || len(out) == 4 {
			return
		}
		for _, o := range out {
			if strings.EqualFold(o, v) {
				return
			}
		}
		out = append(out, v)
	}
	forms := func(s string) {
		add(s)
		add(strings.ReplaceAll(s, "-", " "))
		add(strings.ReplaceAll(s, " ", "-"))
		add(strings.NewReplacer(" ", "", "-", "").Replace(s))
		// letters then digits: "SX1626" → "SX 1626"
		if i := strings.IndexAny(s, "0123456789"); i > 0 && !strings.ContainsAny(s, " -") {
			add(s[:i] + " " + s[i:])
		}
	}
	forms(catno)
	if m := reSpeedPrefix.FindStringSubmatchIndex(catno); m != nil {
		forms(catno[m[2]:])
	}
	return out
}
