package share

import (
	"encoding/json"
	"strings"
	"testing"
)

// SHARE-060: 3,000 items make a JSON under 1 MB without covers.
func TestListSize(t *testing.T) {
	l := List{Kind: KindLibrary, Title: "Our library", ExpiresAt: "2026-12-09T23:00:00Z", GeneratedAt: "2026-12-09T19:00:00Z"}
	for i := range 3000 {
		l.Items = append(l.Items, Entry{Title: "Wiedźmin: Ostatnie życzenie, wydanie kolekcjonerskie " + strings.Repeat("x", i%20),
			People: "Andrzej Sapkowski, Jan Kowalski", Year: 2014, Publisher: "Wydawnictwo SuperNowa", Media: "book", Format: "Hardcover", Lent: i%10 == 0})
	}
	b, _ := json.Marshal(l)
	if len(b) >= 1<<20 {
		t.Fatalf("3000 items: %d bytes", len(b))
	}
}

func TestTokenShape(t *testing.T) {
	tok := newToken()
	if !ValidTokenShape(tok) || ValidTokenShape("assets") || ValidTokenShape(tok+"x") {
		t.Fatalf("token %q", tok)
	}
	if hashToken(tok) == tok || len(hashToken(tok)) != 64 {
		t.Fatal("hash")
	}
}
