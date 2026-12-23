package platform

import (
	"strconv"
	"strings"
)

// startsFormula reports whether a spreadsheet would read s as a formula: it
// starts with =, +, -, @, a tab or a carriage return and is not just a number
// or a single character.
func startsFormula(s string) bool {
	if len(s) < 2 || !strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err != nil
}

// SheetText makes text safe for a CSV that people open in a spreadsheet
// (EXP-040): a title such as =HYPERLINK(…) gets a leading apostrophe and stays
// text. A text that already looks guarded gets one more, so SheetTextBack
// always returns the original.
func SheetText(s string) string {
	if startsFormula(strings.TrimLeft(s, "'")) {
		return "'" + s
	}
	return s
}

// SheetTextBack undoes SheetText (IMP-010: our own CSV reads back unchanged).
func SheetTextBack(s string) string {
	if strings.HasPrefix(s, "'") && startsFormula(strings.TrimLeft(s, "'")) {
		return s[1:]
	}
	return s
}
