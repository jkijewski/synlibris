package share

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/settings"
)

// spec: SHARE-020 — "the evening" ends at the phone's next midnight; the
// longest library link lives 30 days, a wishlist link 60.
func TestExpiry(t *testing.T) {
	now := time.Date(2026, 12, 18, 19, 30, 0, 0, time.UTC)
	cases := []struct {
		v      string
		offset int
		want   time.Time
	}{
		{"2h", 0, now.Add(2 * time.Hour)},
		{"evening", 60, time.Date(2026, 12, 18, 23, 0, 0, 0, time.UTC)},   // Warsaw midnight
		{"evening", -300, time.Date(2026, 12, 19, 5, 0, 0, 0, time.UTC)},  // New York midnight
		{"evening", 330, time.Date(2026, 12, 19, 18, 30, 0, 0, time.UTC)}, // India: already after midnight there
		{"1d", 0, now.Add(24 * time.Hour)},
		{"7d", 0, now.Add(7 * 24 * time.Hour)},
		{"30d", 0, now.Add(MaxValidity)},
		{"60d", 0, now.Add(MaxWishValidity)},
	}
	for _, c := range cases {
		got, err := Expiry(now, c.v, c.offset)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("%s %+d: %v %v, want %v", c.v, c.offset, got, err, c.want)
		}
	}
	for _, bad := range []struct {
		v      string
		offset int
	}{{"forever", 0}, {"evening", 15 * 60}} {
		if _, err := Expiry(now, bad.v, bad.offset); !errors.Is(err, platform.ErrInvalid) {
			t.Errorf("%s %d accepted: %v", bad.v, bad.offset, err)
		}
	}
}

// spec: SHARE-030 — presentation options are checked and get defaults.
func TestOptionsCheck(t *testing.T) {
	o := Options{}
	if err := o.check(); err != nil || o.Lent != "show" || o.Validity != "evening" || o.Media == nil {
		t.Fatalf("defaults: %+v %v", o, err)
	}
	for _, bad := range []Options{{Lent: "maybe"}, {Media: []string{"scroll"}}, {Validity: "60d"}} {
		if err := bad.check(); !errors.Is(err, platform.ErrInvalid) {
			t.Errorf("%+v accepted: %v", bad, err)
		}
	}
}

// spec: SHARE-030 — which copies a library share shows (design 06 defaults).
func TestIncludes(t *testing.T) {
	def := DefaultOptions()
	all := Options{Lent: "show", Borrowed: true, Former: true}
	hide := Options{Lent: "hide"}
	books := Options{Lent: "show", Media: []string{"book"}}
	cases := []struct {
		name          string
		o             Options
		media         string
		statuses      []string
		include, lent bool
	}{
		{"at home", def, "book", []string{catalog.StatusInLibrary}, true, false},
		{"at home and lent", def, "book", []string{catalog.StatusLentOut, catalog.StatusInLibrary}, true, false},
		{"lent, shown", def, "book", []string{catalog.StatusLentOut}, true, true},
		{"lent, hidden", hide, "book", []string{catalog.StatusLentOut}, false, true},
		{"borrowed, default", def, "book", []string{catalog.StatusBorrowed}, false, false},
		{"borrowed, asked", all, "book", []string{catalog.StatusBorrowed}, true, false},
		{"former, default", def, "book", []string{catalog.StatusFormer}, false, false},
		{"former, asked", all, "book", []string{catalog.StatusFormer}, true, false},
		{"other media", books, "vinyl", []string{catalog.StatusInLibrary}, false, false},
		{"no copies", def, "book", nil, false, false},
	}
	for _, c := range cases {
		inc, lent := Includes(c.o, c.media, c.statuses)
		if inc != c.include || (inc && lent != c.lent) {
			t.Errorf("%s: include=%v lent=%v", c.name, inc, lent)
		}
	}
}

// spec: SHARE-045 — "Where to buy" searches the code, else title and people.
func TestBuyLink(t *testing.T) {
	if l := BuyLink(Wished{Code: "9788308049419", Title: "Solaris"}); !strings.HasSuffix(l, "q=9788308049419") {
		t.Errorf("with code: %s", l)
	}
	if l := BuyLink(Wished{Title: "Solaris", People: "Stanisław Lem"}); !strings.Contains(l, "q=Solaris+Stanis") {
		t.Errorf("without code: %s", l)
	}
	if l := BuyLink(Wished{}); l != "" {
		t.Errorf("empty: %s", l)
	}
}

// spec: LKP-150 — Discogs images never reach visitors; cached covers only while they may be kept.
func TestCoverShareable(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	if coverShareable("discogs", "", now) {
		t.Error("Discogs cover shared")
	}
	if !coverShareable("openlibrary", "", now) {
		t.Error("Open Library cover not shared")
	}
	if coverShareable("googlebooks", now.Add(-time.Hour).Format(time.RFC3339Nano), now) {
		t.Error("expired cached cover shared")
	}
	if !coverShareable("googlebooks", now.Add(time.Hour).Format(time.RFC3339Nano), now) {
		t.Error("valid cached cover not shared")
	}
}

// spec: SHARE-090 — the link uses the remote address when there is one.
func TestLinkBase(t *testing.T) {
	c := settings.Connection{LocalAddress: "https://192.168.1.10", SharePort: 9444}
	if got := LinkBase(c); got != "https://192.168.1.10:9444/s/" {
		t.Errorf("local: %s", got)
	}
	c.RemoteAddress = "https://library.example.com"
	if got := LinkBase(c); got != "https://library.example.com:9444/s/" {
		t.Errorf("remote: %s", got)
	}
	if LinkBase(settings.Connection{}) != "" {
		t.Error("no address")
	}
}
