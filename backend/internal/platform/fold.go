package platform

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Letters that are separate letters in Unicode rather than a base letter with
// an accent, so removing combining marks does not fold them (SRCH-020).
var foldTable = map[rune]string{
	'ł': "l", 'Ł': "l", 'ø': "o", 'Ø': "o", 'đ': "d", 'Đ': "d", 'ð': "d", 'Ð': "d",
	'ß': "ss", 'æ': "ae", 'Æ': "ae", 'œ': "oe", 'Œ': "oe", 'þ': "th", 'Þ': "th",
	'ı': "i", 'ħ': "h", 'Ħ': "h", 'ŀ': "l", 'Ŀ': "l", 'ŧ': "t", 'Ŧ': "t",
}

// Fold returns s in lower case with accents removed and special letters
// replaced, so "Łódź", "lodz" and "LODZ" are equal (SRCH-020).
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if rep, ok := foldTable[r]; ok {
			b.WriteString(rep)
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return norm.NFC.String(b.String())
}

// leading articles ignored when sorting by title (SRCH-040).
var articles = []string{"the ", "a ", "an ", "der ", "die ", "das ", "le ", "la ", "les ", "l'", "el ", "il "}

// SortKey folds s and drops a leading article and punctuation for sorting.
func SortKey(s string) string {
	f := strings.TrimSpace(Fold(s))
	for _, a := range articles {
		if strings.HasPrefix(f, a) && len(f) > len(a) {
			f = f[len(a):]
			break
		}
	}
	return strings.TrimLeftFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
