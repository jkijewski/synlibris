package lookup

import (
	"net/http"
	"testing"
	"time"
)

func TestCacheKeep(t *testing.T) {
	now := time.Date(2026, 12, 9, 13, 0, 0, 0, time.UTC)
	h := func(kv ...string) http.Header {
		x := http.Header{}
		for i := 0; i < len(kv); i += 2 {
			x.Add(kv[i], kv[i+1])
		}
		return x
	}
	for _, c := range []struct {
		name string
		h    http.Header
		want time.Duration
	}{
		// what Google's cover images send (checked 2026-12-09): max-age wins over Expires
		{"google", h("Cache-Control", "private, max-age=86400", "Expires", "Wed, 09 Dec 2026 13:00:00 GMT", "Date", "Wed, 09 Dec 2026 13:00:00 GMT"), 24 * time.Hour},
		{"no-store", h("Cache-Control", "no-store"), 0},
		{"no-cache", h("Cache-Control", "public, no-cache"), 0},
		{"max-age=0", h("Cache-Control", "max-age=0"), 0},
		{"expires", h("Expires", "Wed, 09 Dec 2026 19:00:00 GMT", "Date", "Wed, 09 Dec 2026 13:00:00 GMT"), 6 * time.Hour},
		{"expires past", h("Expires", "Wed, 09 Dec 2026 12:00:00 GMT"), 0},
		{"bad expires", h("Expires", "0"), 0},
		{"nothing", h(), DefaultCacheKeep},
	} {
		if got := CacheKeep(c.h, now); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
