package lookup

import "testing"

// spec: LKP-010, LKP-020
func TestNormalize(t *testing.T) {
	c, ok := Normalize("83-08-00012-6")
	if !ok || c.ISBN10 != "8308000126" || c.ISBN13 != "9788308000120" || c.Class != "book" {
		t.Fatalf("%+v %v", c, ok)
	}
	if _, ok := Normalize("83-08-00012-5"); ok {
		t.Error("wrong check digit accepted")
	}
	c, ok = Normalize("978-83-8196-246-9 51990")
	if !ok || c.ISBN13 != "9788381962469" || c.AddOn != "51990" || c.ISBN10 != "8381962463" {
		t.Errorf("add-on: %+v", c)
	}
	c, ok = Normalize("9791032305690")
	if !ok || c.ISBN10 != "" || c.Class != "book" {
		t.Errorf("979: %+v", c)
	}
	c, ok = Normalize("5054197321368")
	if !ok || c.Class != "music_or_film" || c.UPC12 != "" {
		t.Errorf("ean: %+v", c)
	}
	c, ok = Normalize("075678264221")
	if !ok || c.Kind != "upc" || c.EAN13 != "0075678264221" {
		t.Errorf("upc: %+v %v", c, ok)
	}
	c, ok = Normalize("9770317847001")
	if !ok || c.Class != "periodical" || c.ISSN != "03178471" {
		t.Errorf("977: %+v", c)
	}
	c, ok = Normalize("ISSN 0317-8471")
	if !ok || c.Kind != "issn" {
		t.Errorf("issn: %+v %v", c, ok)
	}
}
