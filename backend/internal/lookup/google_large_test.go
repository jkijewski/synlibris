package lookup

import "testing"

// A search answer's 128 px preview is asked for at up to 1200 px first.
func TestGoogleLarge(t *testing.T) {
	u := "https://books.google.com/books/content?id=jLRRLwEACAAJ&printsec=frontcover&img=1&zoom=1&source=gbs_api"
	got := googleLarge(u)
	if len(got) != 2 || got[0] != u+"&fife=w1200" || got[1] != u {
		t.Fatalf("%v", got)
	}
	if got := googleLarge("https://example.org/x.jpg"); len(got) != 1 {
		t.Fatalf("other hosts untouched: %v", got)
	}
}
