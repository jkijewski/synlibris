package lookup

import (
	"os"
	"testing"
)

// Catalogue answers are outside data: no answer may panic a parser
// (a panic would fail the lookup, see platform.Safely). Run longer with
// go test -run=^$ -fuzz=FuzzParseMARCXML ./internal/lookup

func seed(f *testing.F, files ...string) {
	for _, n := range files {
		if b, err := os.ReadFile("testdata/" + n); err == nil {
			f.Add(b)
		}
	}
	f.Add([]byte{})
	f.Add([]byte("{}"))
	f.Add([]byte("<x/>"))
}

func FuzzParseBN(f *testing.F) {
	seed(f, "bn_9788381962469.json", "bn_dvd_80027.json")
	f.Fuzz(func(t *testing.T, b []byte) { parseBN(b) })
}

func FuzzParseEISBN(f *testing.F) {
	seed(f, "eisbn_9788381962469.xml")
	f.Fuzz(func(t *testing.T, b []byte) { parseEISBN(b) })
}

func FuzzParseMARCXML(f *testing.F) {
	seed(f, "dnb_9783257229530.xml", "dnb_5099902894225.xml")
	f.Fuzz(func(t *testing.T, b []byte) {
		ms, err := parseMARCXML(b)
		if err != nil {
			return
		}
		for _, m := range ms {
			m.toRecord("dnb")
		}
	})
}

func FuzzParseBnF(f *testing.F) {
	seed(f, "bnf_9782070612758.xml", "bnf_film_synthetic.xml")
	f.Fuzz(func(t *testing.T, b []byte) { parseBnF(b) })
}

func FuzzParseNDL(f *testing.F) {
	seed(f, "ndl_9784101010014.xml")
	f.Fuzz(func(t *testing.T, b []byte) { parseNDL(b) })
}

func FuzzParseGoogle(f *testing.F) {
	seed(f, "googlebooks_9780261103573.json")
	f.Fuzz(func(t *testing.T, b []byte) { parseGoogle(b) })
}

func FuzzParseDiscogsRelease(f *testing.F) {
	seed(f, "discogs_release_3421365.json")
	f.Fuzz(func(t *testing.T, b []byte) { parseDiscogsRelease(b) })
}

func FuzzNormalize(f *testing.F) {
	for _, s := range []string{"9788381962469", "83-8196-246-X", "978-83-8196246-9", "5099902894225", "0-306-40615-2", "977123456700", "ISSN 0317-8471", "", "x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if c, ok := Normalize(s); ok {
			if c.Primary() == "" {
				t.Errorf("Normalize(%q) ok without a primary code", s)
			}
			if c.Kind == "issn" {
				return // a bare 8-digit ISSN reads as an EAN-8 unless marked "ISSN"
			}
			if again, ok2 := Normalize(c.Primary()); !ok2 || again.Primary() != c.Primary() {
				t.Errorf("Normalize(%q) = %q, but that normalises to %q (%v)", s, c.Primary(), again.Primary(), ok2)
			}
		}
	})
}
