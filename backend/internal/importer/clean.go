package importer

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

func decode1250(b []byte) string {
	s, err := charmap.Windows1250.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}

// mojibake marks: UTF-8 bytes of Central European letters read as
// Windows-1250 / -1252 / ISO-8859-2 start with these characters.
const mojibakeLead = "ÄĹĂÅÃÂÐŘ"

// FixMojibake repairs UTF-8 text that was decoded as a single-byte code page
// and encoded again (IMP-060), e.g. "Fabryka SĹ‚Ăłw" → "Fabryka Słów". Text
// that does not get better is returned unchanged.
func FixMojibake(s string) string {
	if !strings.ContainsAny(s, mojibakeLead) {
		return s
	}
	best, bestScore := s, mojibakeScore(s)
	for _, cm := range []*charmap.Charmap{charmap.Windows1250, charmap.Windows1252, charmap.ISO8859_2} {
		b, err := cm.NewEncoder().Bytes([]byte(s))
		if err != nil || !utf8.Valid(b) {
			continue
		}
		if sc := mojibakeScore(string(b)); sc < bestScore {
			best, bestScore = string(b), sc
		}
	}
	return best
}

func mojibakeScore(s string) int {
	n := 0
	for _, r := range s {
		if strings.ContainsRune(mojibakeLead, r) || r == utf8.RuneError || (r >= 0x80 && r < 0xA0) {
			n++
		}
	}
	return n
}

var (
	reTrailSlash   = regexp.MustCompile(`\s*[/:;,=]\s*$`)
	reBracketTail  = regexp.MustCompile(`\s*\[[^\]]*\]\s*$`)
	reShopTag      = regexp.MustCompile(`(?i)\s*\[(ksi\S*|book|e-?book|audiobook|druk|kniha|buch|livre)\]\s*$`)
	reEditionParen = regexp.MustCompile(`(?i)\s*\((polish|english|german|french|spanish|italian|kindle)\s+edition\)\s*$`)
	reYear         = regexp.MustCompile(`\b(1[4-9]\d\d|20\d\d|2100)\b`)
	reSpaces       = regexp.MustCompile(`\s+`)
)

// CleanTitle trims catalogue punctuation and shop suffixes and splits a
// "Title : subtitle" (IMP-060).
func CleanTitle(s string) (title, subtitle string) {
	s = strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
	for {
		t := reTrailSlash.ReplaceAllString(s, "")
		t = reShopTag.ReplaceAllString(t, "")
		if m := reBracketTail.FindString(t); m != "" && isUpperish(m) {
			t = strings.TrimSpace(t[:len(t)-len(m)])
		}
		t = reEditionParen.ReplaceAllString(t, "")
		if t == s {
			break
		}
		s = t
	}
	if i := strings.Index(s, " : "); i > 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+3:])
	}
	return s, ""
}

// isUpperish: "[KSIĄŻKA]", "[BOOK]", "[Druk]" are shop or catalogue tags;
// "[t. 2]" and "[1]" are kept.
func isUpperish(s string) bool {
	letters, upper := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	return letters >= 4 && (upper == letters || strings.EqualFold(strings.Trim(s, " []"), "druk"))
}

// CleanPublisher collapses doubled names: "Bellona Bellona", "Wydawnictwo
// Bosz Wydawnictwo Bosz", "Illuminatio Illuminatio", `Bosz "Bosz"`, and an
// abbreviated repeat such as "Nowe Wydawnictwo Polskie. Nowe Wydaw. Polskie".
func CleanPublisher(s string) string {
	s = strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
	s = strings.TrimRight(s, " ,;:/")
	s = strings.TrimSpace(strings.TrimPrefix(s, "Brand:")) // shop listings
	words := strings.Fields(s)
	// whole name twice
	if n := len(words); n >= 2 && n%2 == 0 && strings.EqualFold(strings.Join(words[:n/2], " "), strings.Join(words[n/2:], " ")) {
		words = words[:n/2]
	}
	// a word repeated at once, or repeated in quotes
	var out []string
	for _, w := range words {
		bare := strings.Trim(w, `"'„”`)
		if len(out) > 0 && strings.EqualFold(strings.Trim(out[len(out)-1], `"'„”`), bare) {
			continue
		}
		if bare != w {
			dup := false
			for _, o := range out {
				if strings.EqualFold(o, bare) {
					dup = true
				}
			}
			if dup {
				continue
			}
		}
		out = append(out, w)
	}
	s = strings.Join(out, " ")
	// "Name. Abbr. Name": a tail that abbreviates the head is dropped
	segs := regexp.MustCompile(`\.\s+`).Split(s, -1)
	for i := 1; i < len(segs); i++ {
		head, tail := strings.Join(segs[:i], ". "), strings.Join(segs[i:], ". ")
		if abbreviates(tail, head) {
			s = head
			break
		}
	}
	return strings.TrimSpace(strings.TrimRight(s, "."))
}

// abbreviates reports whether short's words are prefixes of long's words.
func abbreviates(short, long string) bool {
	sw, lw := strings.Fields(strings.ToLower(strings.ReplaceAll(short, ".", ". "))), strings.Fields(strings.ToLower(long))
	if len(sw) == 0 || len(sw) != len(lw) {
		return false
	}
	for i := range sw {
		if !strings.HasPrefix(lw[i], strings.TrimRight(sw[i], ".")) {
			return false
		}
	}
	return true
}

// Year keeps only the year of "2003", "01/01/2019", "2010-05-01", "[ca 1990]".
func Year(s string) int {
	m := reYear.FindString(s)
	if m == "" {
		return 0
	}
	y, _ := strconv.Atoi(m)
	return y
}

// Pages: 0 or text means unknown.
func Pages(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 || n > 50000 {
		return 0
	}
	return n
}

// People splits an author list ("A, B", "A; B", "A & B").
func People(s string) []string {
	s = strings.NewReplacer(";", ",", " & ", ",", " i ", ",", " and ", ",").Replace(s)
	var out []string
	seen := map[string]bool{}
	for p := range strings.SplitSeq(s, ",") {
		p = strings.TrimSpace(reSpaces.ReplaceAllString(p, " "))
		if p == "" || seen[platform.Fold(p)] {
			continue
		}
		seen[platform.Fold(p)] = true
		out = append(out, p)
	}
	return out
}

// List splits subjects or categories.
func List(s string) []string {
	var out []string
	for _, p := range regexp.MustCompile(`[,;|]`).Split(s, -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Truthy reads "Tak", "Yes", "1", "x", "read".
func Truthy(s string) bool {
	switch platform.Fold(strings.TrimSpace(s)) {
	case "tak", "yes", "y", "true", "1", "x", "read", "przeczytana", "przeczytane", "ja", "oui", "si", "sí":
		return true
	}
	return false
}

// CodeCheck is the outcome of the identifier clean-up (IMP-050).
type CodeCheck struct {
	Code       *lookup.Code // valid code, normalised
	Problem    string       // mistyped, not_a_book, unreadable
	Suggestion string       // unambiguous ISBN-13 correction, to be confirmed
}

// CheckCode normalises an ISBN column value and flags typos.
func CheckCode(raw string) CodeCheck {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return CodeCheck{}
	}
	d := digitsX(raw)
	// ISBN-13 typed with a wrong prefix (918, 987, 387…): the 978 form with
	// its check digit recomputed, confirmed later by a catalogue
	if len(d) == 13 && badPrefix(d) {
		cc := CodeCheck{Problem: "mistyped"}
		var cands []string
		for _, pre := range []string{"978", "979"} {
			s := pre + d[3:12]
			if c, ok := lookup.Normalize(s + ean13Check(s)); ok && c.Class == "book" {
				cands = append(cands, c.ISBN13)
			}
			if c, ok := lookup.Normalize(pre + d[3:]); ok && c.Class == "book" && (len(cands) == 0 || c.ISBN13 != cands[len(cands)-1]) {
				cands = append(cands, c.ISBN13)
			}
		}
		if len(cands) > 0 {
			// prefer the form that keeps the typed check digit when valid
			for _, c := range cands {
				if c[12] == d[12] {
					cc.Suggestion = c
					return cc
				}
			}
			cc.Suggestion = cands[0]
		}
		return cc
	}
	if c, ok := lookup.Normalize(raw); ok {
		if c.Class != "book" {
			return CodeCheck{Code: &c, Problem: "not_a_book"}
		}
		return CodeCheck{Code: &c}
	}
	var cands []string
	add := func(s string) {
		if c, ok := lookup.Normalize(s); ok && c.Class == "book" {
			if slices.Contains(cands, c.ISBN13) {
				return
			}
			cands = append(cands, c.ISBN13)
		}
	}
	if len(d) == 14 || len(d) == 11 {
		for i := range d {
			add(d[:i] + d[i+1:])
		}
	}
	cc := CodeCheck{Problem: "mistyped"}
	if len(cands) == 1 {
		cc.Suggestion = cands[0]
	}
	if len(d) < 10 {
		cc.Problem = "unreadable"
	}
	return cc
}

func digitsX(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' || r == 'X' || r == 'x' {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// Vocab is the set of correctly spelled words with national letters seen in
// a file, used to repair lossy mojibake ("Fabryka SĹĂlw" → "Fabryka Słów"
// when "Słów" appears elsewhere in the file).
type Vocab map[string]bool

// AddText adds the good words of s.
func (v Vocab) AddText(s string) {
	for _, w := range strings.FieldsFunc(s, notWordRune) {
		if special(w) > 0 && mojibakeScore(w) == 0 {
			v[w] = true
		}
	}
}

func notWordRune(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }

// Repair replaces each broken word that matches exactly one vocabulary word.
func (v Vocab) Repair(s string) string {
	if mojibakeScore(s) == 0 {
		return s
	}
	var b strings.Builder
	word := []rune{}
	flush := func() {
		if len(word) > 0 {
			w := string(word)
			if mojibakeScore(w) > 0 {
				var hit string
				n := 0
				for cand := range v {
					if lossyMatch([]rune(w), []rune(cand)) {
						if cand != hit {
							hit = cand
							n++
						}
					}
				}
				if n == 1 {
					w = hit
				}
			}
			b.WriteString(w)
			word = word[:0]
		}
	}
	for _, r := range s {
		if notWordRune(r) && !strings.ContainsRune(mojibakeLead, r) && !(r >= 0x80 && unicode.IsPrint(r) && !unicode.IsSpace(r) && !unicode.IsPunct(r)) {
			flush()
			b.WriteRune(r)
			continue
		}
		word = append(word, r)
	}
	flush()
	return b.String()
}

// lossyMatch: a lead character stands for one national letter of the
// candidate and may swallow the character after it (the lost second byte).
func lossyMatch(p, v []rune) bool {
	memo := map[[2]int]bool{}
	var m func(i, j int) bool
	m = func(i, j int) bool {
		if i == len(p) {
			return j == len(v)
		}
		k := [2]int{i, j}
		if r, ok := memo[k]; ok {
			return r
		}
		res := false
		if strings.ContainsRune(mojibakeLead, p[i]) {
			if j < len(v) && v[j] > unicode.MaxASCII {
				res = m(i+1, j+1) || (i+1 < len(p) && m(i+2, j+1))
			}
		} else if j < len(v) && unicode.ToLower(p[i]) == unicode.ToLower(v[j]) {
			res = m(i+1, j+1)
		}
		memo[k] = res
		return res
	}
	return len(v) >= 2 && m(0, 0)
}

func special(s string) int {
	n := 0
	for _, r := range s {
		if r > unicode.MaxASCII && unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

func badPrefix(d string) bool {
	for _, p := range []string{"918", "987", "387", "879", "798", "917"} {
		if strings.HasPrefix(d, p) {
			return true
		}
	}
	return false
}

func ean13Check(d12 string) string {
	sum := 0
	for i, r := range d12 {
		n := int(r - '0')
		if i%2 == 1 {
			n *= 3
		}
		sum += n
	}
	return strconv.Itoa((10 - sum%10) % 10)
}
