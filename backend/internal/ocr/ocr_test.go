package ocr

import (
	"context"
	"image"
	_ "image/jpeg"
	"os"
	"strings"
	"testing"
	"time"
)

// Models dir: SYNLIBRIS_MODELS (tests are skipped without the models).
func engine(t *testing.T) *Engine {
	dir := os.Getenv("SYNLIBRIS_MODELS")
	if dir == "" {
		dir = "../../../ocr/models"
	}
	e, err := Load(dir)
	if err != nil {
		t.Skip("OCR models not available:", err)
	}
	return e
}

func TestDict(t *testing.T) {
	e := engine(t)
	if len(e.chars) != 837 || e.chars[0] != "0" || e.chars[len(e.chars)-1] != " " {
		t.Errorf("dict %d %q %q", len(e.chars), e.chars[0], e.chars[len(e.chars)-1])
	}
}

func readPhoto(t *testing.T, p string) image.Image {
	f, err := os.Open(p)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestSyntheticPages(t *testing.T) {
	e := engine(t)
	for p, want := range map[string][]string{
		"testdata/synthetic_cover.jpg":     {"Peter Bruce", "Żeglowanie", "w trudnych", "warunkach", "Wydanie 6", "Alma-Press"},
		"testdata/synthetic_copyright.jpg": {"Tytuł oryginału: Heavy Weather Sailing", "ISBN 978-83-7020-848-6", "Tłumaczenie: Milka Jung, Jacek Kijewski"},
	} {
		img := readPhoto(t, p)
		start := time.Now()
		lines, err := e.Recognize(context.Background(), img)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range lines {
			got = append(got, l.Text)
		}
		t.Logf("%s (%v): %q", p, time.Since(start), got)
		all := strings.Join(got, "\n")
		for _, w := range want {
			if !strings.Contains(all, w) {
				t.Errorf("%s: missing %q", p, w)
			}
		}
	}
}
