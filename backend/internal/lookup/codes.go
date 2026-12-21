package lookup

import (
	"strings"
)

// Code is a normalised barcode or identifier (LKP-010).
type Code struct {
	Raw    string `json:"raw"`
	Kind   string `json:"kind"`  // isbn, issn, ean, upc
	Class  string `json:"class"` // book, periodical, music_or_film
	ISBN13 string `json:"isbn13,omitempty"`
	ISBN10 string `json:"isbn10,omitempty"`
	EAN13  string `json:"ean13,omitempty"`
	UPC12  string `json:"upc12,omitempty"`
	ISSN   string `json:"issn,omitempty"`
	AddOn  string `json:"add_on,omitempty"`
}

// Forms returns every stored form of the code, for "do we have it" checks.
func (c Code) Forms() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range []string{c.ISBN13, c.ISBN10, c.EAN13, c.UPC12, c.ISSN} {
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// Primary is the form used as the cache key.
func (c Code) Primary() string {
	switch {
	case c.ISBN13 != "":
		return c.ISBN13
	case c.EAN13 != "":
		return c.EAN13
	case c.ISSN != "":
		return c.ISSN
	}
	return c.UPC12
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r >= '0' && r <= '9' || r == 'X' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// ean13Check computes the check digit of the first 12 digits (also ISBN-13).
func ean13Check(d string) byte {
	sum := 0
	for i := range 12 {
		v := int(d[i] - '0')
		if i%2 == 1 {
			v *= 3
		}
		sum += v
	}
	return byte('0' + (10-sum%10)%10)
}

func isbn10Check(d string) byte {
	sum := 0
	for i := range 9 {
		sum += int(d[i]-'0') * (10 - i)
	}
	c := (11 - sum%11) % 11
	if c == 10 {
		return 'X'
	}
	return byte('0' + c)
}

func issnCheck(d string) byte {
	sum := 0
	for i := range 7 {
		sum += int(d[i]-'0') * (8 - i)
	}
	c := (11 - sum%11) % 11
	if c == 10 {
		return 'X'
	}
	return byte('0' + c)
}

// ValidISBN10 checks an ISBN-10 (no hyphens).
func ValidISBN10(d string) bool {
	return len(d) == 10 && allDigits(d[:9]) && (d[9] >= '0' && d[9] <= '9' || d[9] == 'X') && isbn10Check(d) == d[9]
}

// ValidEAN13 checks an EAN-13 / ISBN-13.
func ValidEAN13(d string) bool { return len(d) == 13 && allDigits(d) && ean13Check(d) == d[12] }

// ISBN10To13 converts an ISBN-10.
func ISBN10To13(d string) string {
	s := "978" + d[:9]
	return s + string(ean13Check(s+"0"))
}

// ISBN13To10 converts a 978 ISBN-13; "" for 979.
func ISBN13To10(d string) string {
	if !strings.HasPrefix(d, "978") {
		return ""
	}
	s := d[3:12]
	return s + string(isbn10Check(s+"0"))
}

// Normalize strips add-ons, validates check digits and derives all forms.
// ok is false for a code with a wrong check digit or an unknown shape.
func Normalize(raw string) (Code, bool) {
	c := Code{Raw: raw}
	d := digitsOnly(raw)
	// EAN-2 / EAN-5 add-ons after EAN-13 or UPC-A
	switch len(d) {
	case 15, 18:
		c.AddOn, d = d[13:], d[:13]
	case 14, 17:
		c.AddOn, d = d[12:], d[:12]
	}
	switch {
	case len(d) == 10 && ValidISBN10(d):
		c.Kind, c.Class, c.ISBN10 = "isbn", "book", d
		c.ISBN13 = ISBN10To13(d)
		c.EAN13 = c.ISBN13
	case len(d) == 8 && allDigits(d[:7]) && issnCheck(d) == d[7] && strings.Contains(strings.ToUpper(raw), "ISSN") || len(d) == 8 && d[7] == 'X' && allDigits(d[:7]) && issnCheck(d) == 'X':
		c.Kind, c.Class, c.ISSN = "issn", "periodical", d
	case len(d) == 13 && ValidEAN13(d):
		c.EAN13 = d
		switch {
		case strings.HasPrefix(d, "978") || strings.HasPrefix(d, "979"):
			c.Kind, c.Class, c.ISBN13 = "isbn", "book", d
			c.ISBN10 = ISBN13To10(d)
		case strings.HasPrefix(d, "977"):
			c.Kind, c.Class = "ean", "periodical"
			s := d[3:10]
			c.ISSN = s + string(issnCheck(s+"0"))
		default:
			c.Kind, c.Class = "ean", "music_or_film"
			if d[0] == '0' {
				c.UPC12 = d[1:]
			}
		}
	case len(d) == 12 && allDigits(d) && ValidEAN13("0"+d):
		c.Kind, c.Class, c.UPC12, c.EAN13 = "upc", "music_or_film", d, "0"+d
	case len(d) == 8 && allDigits(d) && ValidEAN13("00000"+d):
		c.Kind, c.Class, c.EAN13 = "ean", "music_or_film", d
	default:
		return c, false
	}
	return c, true
}
