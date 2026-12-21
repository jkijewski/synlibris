package importer

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Reading the values of other catalogues' columns (IMP-010): media types,
// shelves and reading states, ratings, dates, money, copy statuses.

// mediaWords are other catalogues' names for our media types (Libib's
// item_type, a typed "Blu-ray", Polish words).
var mediaWords = map[string]string{
	"music": "cd", "album": "cd", "audio cd": "cd", "plyta": "cd", "plyta cd": "cd", "lp": "vinyl", "winyl": "vinyl", "record": "vinyl",
	"movie": "dvd", "film": "dvd", "video": "dvd", "blu-ray": "bluray", "blu ray": "bluray", "bd": "bluray", "kaseta": "cassette",
	"ksiazka": "book", "books": "book", "komiks": "comic", "magazine": "periodical", "czasopismo": "periodical",
	"video game": "game", "videogame": "game", "gra": "game", "box set": "box", "boxset": "box",
}

// mediaTypeOf reads a media type column; "" when the value says nothing.
func mediaTypeOf(v string) string {
	f := platform.Fold(strings.TrimSpace(v))
	if f == "" {
		return ""
	}
	if t, ok := mediaWords[f]; ok {
		return t
	}
	for _, t := range mediatype.All() {
		if f == t.Name || f == platform.Fold(t.Label) {
			return t.Name
		}
	}
	return ""
}

var (
	readWords   = map[string]bool{"read": true, "przeczytane": true, "przeczytana": true, "przeczytany": true, "completed": true, "finished": true}
	partlyWords = map[string]bool{"currently-reading": true, "currently reading": true, "teraz czytam": true, "czytam teraz": true,
		"in progress": true, "paused": true, "did-not-finish": true, "did not finish": true, "partly": true}
	toReadWords = map[string]bool{"to-read": true, "to read": true, "want to read": true, "chce przeczytac": true, "wishlist": true}
)

// readState reads a "read" column: read, partly or "" (not read).
func readState(v string) string {
	f := platform.Fold(strings.TrimSpace(v))
	switch {
	case readWords[f] || Truthy(v):
		return "read"
	case partlyWords[f]:
		return "partly"
	}
	return ""
}

// shelfState reads a shelves column (Goodreads' exclusive shelf,
// Lubimyczytać's shelf list, StoryGraph's read status): the reading state,
// and whether the book is only on a "want to read" shelf: those books are
// not owned and are not imported.
func shelfState(v string) (state string, toRead bool) {
	for _, s := range strings.Split(v, ",") {
		f := platform.Fold(strings.TrimSpace(s))
		switch {
		case readWords[f]:
			state = "read"
		case partlyWords[f] && state == "":
			state = "partly"
		case toReadWords[f]:
			toRead = true
		}
	}
	return state, toRead && state == ""
}

// rating turns a file's rating into 1–5 hearts (0: none). tenPoint:
// Lubimyczytać rates from 1 to 10.
func rating(v string, tenPoint bool) int {
	v = strings.TrimSpace(strings.ReplaceAll(v, ",", "."))
	if i := strings.Index(v, "/"); i > 0 { // "4/5"
		v = v[:i]
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return 0
	}
	if tenPoint {
		f /= 2
	}
	n := int(math.Ceil(f - 0.25)) // 4.5 hearts and 9/10 → 5; 3.5 → 4
	return max(1, min(5, n))
}

var reDateParts = regexp.MustCompile(`^(\d{4})(?:[-/.](\d{1,2})(?:[-/.](\d{1,2}))?)?(?:[ T].*)?$`)
var reDMY = regexp.MustCompile(`^(\d{1,2})[./-](\d{1,2})[./-](\d{4})$`)

// dateOf reads a date as YYYY-MM-DD, YYYY-MM or YYYY; "" when it is not one.
func dateOf(v string) string {
	v = strings.TrimSpace(v)
	y, m, d := "", "", ""
	if p := reDateParts.FindStringSubmatch(v); p != nil {
		y, m, d = p[1], p[2], p[3]
	} else if p := reDMY.FindStringSubmatch(v); p != nil {
		y, m, d = p[3], p[2], p[1]
	} else {
		return ""
	}
	if m == "" {
		return y
	}
	mm, _ := strconv.Atoi(m)
	if mm < 1 || mm > 12 {
		return y
	}
	if d == "" {
		return y + "-" + pad2(mm)
	}
	dd, _ := strconv.Atoi(d)
	s := y + "-" + pad2(mm) + "-" + pad2(dd)
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return y + "-" + pad2(mm)
	}
	return s
}

// fullDate is dateOf when it is a whole date, else "".
func fullDate(v string) string {
	if d := dateOf(v); len(d) == 10 {
		return d
	}
	return ""
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// money reads "39,90 zł", "$12.50" or "1 200,00"; nil when there is no number.
func money(v string) *float64 {
	var b strings.Builder
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ',' || r == '.':
			b.WriteRune('.')
		}
	}
	s := b.String()
	// "1.200.00" from "1 200,00" or "1,200.00": only the last mark is decimal
	if i := strings.LastIndex(s, "."); i >= 0 {
		s = strings.ReplaceAll(s[:i], ".", "") + s[i:]
	}
	f, err := strconv.ParseFloat(strings.Trim(s, "."), 64)
	if err != nil || f < 0 || f > 1e9 {
		return nil
	}
	return &f
}

// copyStatus reads SynLibris' copy status words (EXP-040).
func copyStatus(v string) string {
	switch strings.ReplaceAll(platform.Fold(strings.TrimSpace(v)), "_", " ") {
	case "lent out", "lent", "wypozyczona", "pozyczona":
		return catalog.StatusLentOut
	case "borrowed":
		return catalog.StatusBorrowed
	case "former":
		return catalog.StatusFormer
	}
	return catalog.StatusInLibrary
}

// leftReason reads "given away" and the like; "" when unknown.
func leftReason(v string) string {
	r := strings.ReplaceAll(platform.Fold(strings.TrimSpace(v)), " ", "_")
	if catalog.FormerReasons[r] {
		return r
	}
	return ""
}

// condition reads a copy's condition; "" when it is not one of ours.
func condition(v string) string {
	c := platform.Fold(strings.TrimSpace(v))
	if catalog.Conditions[c] {
		return c
	}
	return ""
}

// copiesCount reads Libib's copies column: 1 when empty, at most 50.
func copiesCount(v string) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 1 {
		return 1
	}
	return min(n, 50)
}

// minutes reads a running time: "120", "120 min", "1:58:00", "2h 5m".
func minutes(v string) int {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return 0
	}
	if p := strings.Split(v, ":"); len(p) >= 2 {
		h, e1 := strconv.Atoi(p[0])
		m, e2 := strconv.Atoi(p[1])
		if e1 == nil && e2 == nil && len(p) == 3 {
			return h*60 + m
		}
		if e1 == nil && e2 == nil {
			return h*60 + m // "1:58" read as h:mm
		}
	}
	if m := regexp.MustCompile(`^(\d+)\s*h(?:\s*(\d+)\s*m)?`).FindStringSubmatch(v); m != nil {
		h, _ := strconv.Atoi(m[1])
		mm, _ := strconv.Atoi(m[2])
		return h*60 + mm
	}
	n, err := strconv.Atoi(strings.Fields(v)[0])
	if err != nil || n <= 0 || n > 10000 {
		return 0
	}
	return n
}

var reRole = regexp.MustCompile(`^(.*?)\s*\(([^()]+)\)$`)

// others reads SynLibris' "Other people": "Jan Kowalski (illustrator),
// Anna Nowak (translator)"; a name without a role is a contributor.
func others(v string) []catalog.Contributor {
	var out []catalog.Contributor
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		c := catalog.Contributor{Name: p, Role: "contributor"}
		if m := reRole.FindStringSubmatch(p); m != nil && strings.TrimSpace(m[1]) != "" {
			c.Name, c.Role = strings.TrimSpace(m[1]), strings.ToLower(strings.TrimSpace(m[2]))
		}
		out = append(out, c)
	}
	return out
}
