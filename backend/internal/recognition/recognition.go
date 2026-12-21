// Package recognition classifies one photo on the NAS without any mode from
// the phone: first a barcode, then an ISBN/ISSN in the OCR text, then cover or
// title page (ADD-070, ADD-080). OCR engines implement TextRecognizer
// (backend/internal/ocr: PaddleOCR models in a pure-Go interpreter).
package recognition

import (
	"context"
	"fmt"
	"image"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/image/draw"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"

	"github.com/jkijewski/synlibris/backend/internal/diag"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Box is a found region on the photo, in pixels of the uploaded image.
type Box struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Line is one OCR text line.
type Line struct {
	Text string
	Box  Box
}

// TextRecognizer reads text lines from a photo; internal/ocr implements it.
type TextRecognizer interface {
	Recognize(ctx context.Context, img image.Image) ([]Line, error)
}

// Found is one usable code on the photo.
type Found struct {
	Code string `json:"code"`
	Box  *Box   `json:"box,omitempty"`
}

// Result says what kind of thing the photo showed (ADD-080).
type Result struct {
	Kind  string   `json:"kind"` // barcode, isbn, cover, none
	Codes []Found  `json:"codes,omitempty"`
	Text  []string `json:"text,omitempty"` // recognised lines for a cover/title page
	Hint  string   `json:"hint,omitempty"` // ADD-110
	OCR   bool     `json:"ocr_available"`

	Lines    []string `json:"-"` // every OCR line, for debug mode (NFR-200)
	OCRError string   `json:"-"`
}

// Recognizer runs the classification pipeline.
type Recognizer struct {
	OCR TextRecognizer // nil until an engine is available
	// OCRTimeout caps one text recognition run; zero means 45 s, which the
	// phone's 60 s wait for /recognize allows (ADD-080). Tests on slow
	// machines (the race detector on a CI runner) set a longer one.
	OCRTimeout time.Duration
}

// Classify finds a barcode, else an ISBN in the text, else cover text.
func (r *Recognizer) Classify(ctx context.Context, img image.Image) Result {
	res := Result{OCR: r.OCR != nil}
	done := diag.Start(ctx, "barcode")
	f, ok := DecodeBarcode(img)
	done(f.Code)
	if ok {
		res.Kind, res.Codes = "barcode", []Found{f}
		return res
	}
	if r.OCR != nil {
		limit := r.OCRTimeout
		if limit == 0 {
			limit = 45 * time.Second
		}
		octx, cancel := context.WithTimeout(ctx, limit)
		done := diag.Start(ctx, "ocr")
		lines, err := r.OCR.Recognize(octx, img)
		cancel()
		if err != nil {
			res.OCRError = err.Error()
			done("error: " + err.Error())
		} else {
			done(fmt.Sprintf("%d lines", len(lines)))
			for _, l := range lines {
				res.Lines = append(res.Lines, l.Text)
			}
		}
		if err == nil {
			// a copyright page often prints the same ISBN twice (or as
			// ISBN-10 and -13): one code, the first place it was seen
			seen := map[string]bool{}
			for _, l := range lines {
				for _, c := range ExtractCodes(l.Text) {
					if seen[c] {
						continue
					}
					seen[c] = true
					b := l.Box
					res.Codes = append(res.Codes, Found{Code: c, Box: &b})
				}
			}
			if len(res.Codes) > 0 {
				res.Kind = "isbn"
				return res
			}
			res.Text = coverText(lines)
			if len(res.Text) > 0 {
				res.Kind = "cover"
				return res
			}
		}
	}
	res.Kind = "none"
	res.Hint = "Try the back cover or the copyright page (books), or the label or the spine (records)."
	return res
}

// DecodeBarcode looks for EAN-13/8 and UPC-A/E in a photo. A phone photo
// of a back cover often has a small, slightly blurred or tilted barcode, so
// it tries the whole image with two binarizers, then overlapping tiles
// enlarged 2x (more pixels per bar), each also turned by 90°.
func DecodeBarcode(img image.Image) (Found, bool) {
	deadline := time.Now().Add(4 * time.Second)
	gray := toGray(img)
	try := func(g *image.Gray, offX, offY int, scale float64) (Found, bool) {
		src := gozxing.NewLuminanceSourceFromImage(g)
		for _, bin := range []func(gozxing.LuminanceSource) gozxing.Binarizer{gozxing.NewHybridBinarizer, gozxing.NewGlobalHistgramBinarizer} {
			bmp, err := gozxing.NewBinaryBitmap(bin(src))
			if err != nil {
				continue
			}
			// TRY_HARDER also scans the image turned by 90°
			hints := map[gozxing.DecodeHintType]any{gozxing.DecodeHintType_TRY_HARDER: true}
			res, err := oned.NewMultiFormatUPCEANReader(hints).Decode(bmp, hints)
			if err != nil {
				continue
			}
			f := Found{Code: res.GetText()}
			if pts := res.GetResultPoints(); len(pts) >= 2 {
				x0, x1 := pts[0].GetX()/scale+float64(offX), pts[len(pts)-1].GetX()/scale+float64(offX)
				y := pts[0].GetY()/scale + float64(offY)
				h := (x1 - x0) / 2
				f.Box = &Box{X: int(x0), Y: int(y - h/2), W: int(x1 - x0), H: int(h)}
			}
			return f, true
		}
		return Found{}, false
	}
	if f, ok := try(gray, 0, 0, 1); ok {
		return f, true
	}
	// 3×3 overlapping tiles, each half the image, enlarged 2x, read in
	// parallel; the middle ones win ties (barcodes are seldom at the edge)
	b := gray.Bounds()
	tw, th := b.Dx()/2, b.Dy()/2
	order := [][2]int{{1, 1}, {0, 1}, {2, 1}, {1, 0}, {0, 0}, {2, 0}, {1, 2}, {0, 2}, {2, 2}}
	type hit struct {
		f  Found
		ok bool
	}
	hits := make([]hit, len(order))
	sem := make(chan struct{}, max(1, runtime.GOMAXPROCS(0)))
	var wg sync.WaitGroup
	for i, t := range order {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			if time.Now().After(deadline) {
				return
			}
			x0, y0 := b.Min.X+t[0]*tw/2, b.Min.Y+t[1]*th/2
			tile := image.NewGray(image.Rect(0, 0, tw*2, th*2))
			draw.CatmullRom.Scale(tile, tile.Bounds(), gray, image.Rect(x0, y0, x0+tw, y0+th), draw.Src, nil)
			// a decoder panic on an odd tile only loses that tile
			_ = platform.Safely(func() error { hits[i].f, hits[i].ok = try(tile, x0, y0, 2); return nil })
		}()
	}
	wg.Wait()
	for _, h := range hits {
		if h.ok {
			return h.f, true
		}
	}
	return Found{}, false
}

func toGray(img image.Image) *image.Gray {
	if g, ok := img.(*image.Gray); ok {
		return g
	}
	b := img.Bounds()
	g := image.NewGray(b)
	draw.Draw(g, b, img, b.Min, draw.Src)
	return g
}

var (
	reISBN = regexp.MustCompile(`(?i)(?:ISBN(?:-1[03])?\s*[:.]?\s*)?((?:97[89][\s\-.,:]?)?[0-9OIlSBZ|](?:[\s\-.,:]?[0-9OIlSBZ|]){8}[\s\-.,:]?[0-9X])`)
	reISSN = regexp.MustCompile(`(?i)ISSN\s*[:.]?\s*([0-9]{4}[\s\-]?[0-9]{3}[0-9X])`)
	fix    = strings.NewReplacer("O", "0", "o", "0", "I", "1", "l", "1", "|", "1", "S", "5", "B", "8", "Z", "2")
)

// ExtractCodes finds ISBNs and ISSNs in OCR text, fixes typical OCR confusions
// and keeps only numbers with a valid check digit (ADD-080). ISBNs are
// returned as ISBN-13.
func ExtractCodes(text string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, m := range reISBN.FindAllStringSubmatch(text, -1) {
		raw := m[1]
		// keep the final X of an ISBN-10, fix the rest
		last := raw[len(raw)-1:]
		cand := fix.Replace(raw[:len(raw)-1]) + strings.ToUpper(last)
		if c, ok := lookup.Normalize(cand); ok && c.Class == "book" {
			add(c.ISBN13)
		}
	}
	for _, m := range reISSN.FindAllStringSubmatch(text, -1) {
		if c, ok := lookup.Normalize("ISSN " + m[1]); ok && c.Kind == "issn" {
			add(c.ISSN)
		}
	}
	return out
}

// coverText orders cover lines for a title search: the title first (the
// largest lettering, consecutive lines joined), then the line that looks
// most like an author's name, then the rest in reading order. Many covers
// print the author as large as the title: a name at the start or end of the
// large lettering becomes the author (ADD-080).
func coverText(lines []Line) []string {
	var maxH int
	for _, l := range lines {
		if strings.TrimSpace(l.Text) != "" {
			maxH = max(maxH, l.Box.H)
		}
	}
	var title []string
	used := map[int]bool{}
	for i, l := range lines {
		t := strings.TrimSpace(l.Text)
		if t == "" {
			used[i] = true
			continue
		}
		if float64(l.Box.H) >= 0.75*float64(maxH) {
			title = append(title, t)
			used[i] = true
		}
	}
	var author string
	// the large lettering is only a name ("John Lee / Hooker" on a CD): the
	// name is the author or artist, and the title is the largest of the other
	// lines that has letters ("BLUES FOR BIG TOWN" in smaller print)
	best := -1
	if n := strings.Join(title, " "); looksLikeName(n) {
		for i, l := range lines {
			if !used[i] && hasLetters(l.Text) && (best < 0 || l.Box.H > lines[best].Box.H) {
				best = i
			}
		}
		if best >= 0 {
			title, author = []string{strings.TrimSpace(lines[best].Text)}, tidyName(n)
			used[best] = true
		}
	}
	if best < 0 {
		title, author = splitAuthor(title)
	}
	var out []string
	if len(title) > 0 {
		out = append(out, cleanTitle(strings.Join(title, " ")))
	}
	if author != "" {
		out = append(out, author)
	} else {
		for i, l := range lines {
			if !used[i] && looksLikeName(l.Text) {
				out = append(out, tidyName(l.Text))
				used[i] = true
				break
			}
		}
	}
	// lines without letters (a price sticker, a stock number) never help a
	// text search; codes in them were already taken by ExtractCodes
	for i, l := range lines {
		if !used[i] && hasLetters(l.Text) {
			out = append(out, strings.TrimSpace(l.Text))
		}
	}
	return out
}

// hasLetters: the text has at least two letters.
func hasLetters(s string) bool {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n >= 2
}

// splitAuthor takes a person's name (one or two lines) off the start, or
// else the end, of the large lettering, keeping at least one title line.
func splitAuthor(big []string) (title []string, author string) {
	for k := min(2, len(big)-1); k >= 1; k-- {
		if n := strings.Join(big[:k], " "); looksLikeName(n) {
			return big[k:], tidyName(n)
		}
	}
	for k := min(2, len(big)-1); k >= 1; k-- {
		if n := strings.Join(big[len(big)-k:], " "); looksLikeName(n) {
			return big[:len(big)-k], tidyName(n)
		}
	}
	return big, ""
}

var reSpacedHyphen = regexp.MustCompile(`\s*[-‐–]\s*`)

// tidyName joins a double surname split by OCR: "Chojnowska - Liskiewicz".
func tidyName(s string) string {
	return strings.Join(strings.Fields(reSpacedHyphen.ReplaceAllString(s, "-")), " ")
}

// nameJoiners join two authors: "Chay i Maureen Blyth", "Sjöwall & Wahlöö".
var nameJoiners = map[string]bool{"i": true, "and": true, "&": true, "und": true, "et": true, "y": true, "e": true, "oraz": true}

// looksLikeName: 2 to 4 words (up to 7 with a joiner between two names),
// each starting with a capital letter, no digits.
func looksLikeName(s string) bool {
	w := strings.Fields(tidyName(s))
	limit := 4
	for i, x := range w {
		if i > 0 && i < len(w)-1 && nameJoiners[strings.ToLower(x)] {
			limit = 7
		}
	}
	if len(w) < 2 || len(w) > limit {
		return false
	}
	for i, x := range w {
		if i > 0 && i < len(w)-1 && nameJoiners[strings.ToLower(x)] {
			continue
		}
		r := []rune(x)
		if !unicode.IsUpper(r[0]) {
			return false
		}
		if slices.ContainsFunc(r, unicode.IsDigit) {
			return false
		}
	}
	return true
}

var (
	reEdgePunct = regexp.MustCompile(`^[\s\p{P}]+|[\s\p{P}]+$`)
	reTailNum   = regexp.MustCompile(`\s+\d{1,4}$`)
	quotes      = strings.NewReplacer(`"`, "", "„", "", "”", "", "“", "", "«", "", "»", "")
)

// cleanTitle drops what OCR adds around a title: stray quotes and dots at
// the ends and a lone number at the end (".Pogoria" na koniec świata 198"),
// and quotation marks (catalogues match the words without them).
func cleanTitle(s string) string {
	t := reTailNum.ReplaceAllString(strings.TrimSpace(quotes.Replace(s)), "")
	t = reEdgePunct.ReplaceAllString(t, "")
	if t == "" {
		return strings.TrimSpace(s)
	}
	return t
}
