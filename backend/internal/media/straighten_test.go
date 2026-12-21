package media

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand"
	"testing"
)

// coverPhoto draws a tilted, perspective-distorted "cover" (red with a
// white stripe) on a noisy grey table.
func coverPhoto(t *testing.T, q [4]pt, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewSource(1))
	// map from the unit square to q, to paint the cover
	m := homography([4]pt{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, q)
	inv := homography(q, [4]pt{{0, 0}, {1, 0}, {1, 1}, {0, 1}})
	_ = m
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u, v := float64(x)+0.5, float64(y)+0.5
			d := inv[6]*u + inv[7]*v + 1
			s := (inv[0]*u + inv[1]*v + inv[2]) / d
			r := (inv[3]*u + inv[4]*v + inv[5]) / d
			n := uint8(rnd.Intn(16))
			c := color.RGBA{120 + n, 118 + n, 115 + n, 255}
			if s >= 0 && s <= 1 && r >= 0 && r <= 1 {
				c = color.RGBA{200, 30, 40, 255}
				if r > 0.4 && r < 0.5 {
					c = color.RGBA{250, 250, 250, 255}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestStraightenFindsTiltedCover(t *testing.T) {
	// a 2:3 cover photographed from a slight angle, turned a little
	q := [4]pt{{230, 160}, {790, 210}, {830, 1050}, {190, 1010}}
	out, err := Straighten(coverPhoto(t, q, 1000, 1200))
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	ratio := float64(b.Dx()) / float64(b.Dy())
	if math.Abs(ratio-0.75) > 0.05 { // longest top/bottom side over longest left/right side of q
		t.Errorf("aspect %.2f (%dx%d), want about 0.75", ratio, b.Dx(), b.Dy())
	}
	// all four corners (a little inside) are cover red, not table grey
	for _, p := range [][2]int{{8, 8}, {b.Dx() - 9, 8}, {8, b.Dy() - 9}, {b.Dx() - 9, b.Dy() - 9}} {
		r, g, _, _ := img.At(p[0], p[1]).RGBA()
		if r>>8 < 150 || g>>8 > 90 {
			t.Errorf("corner %v is %d,%d: background left in the crop", p, r>>8, g>>8)
		}
	}
	// the stripe stays straight: across the width it is at the same height
	row := func(x int) int {
		for y := 0; y < b.Dy(); y++ {
			if r, g, _, _ := img.At(x, y).RGBA(); r>>8 > 220 && g>>8 > 220 {
				return y
			}
		}
		return -1
	}
	if l, r := row(b.Dx()/6), row(b.Dx()*5/6); l < 0 || r < 0 || abs(l-r) > b.Dy()/50 {
		t.Errorf("stripe at %d and %d: not de-skewed", l, r)
	}
}

func TestStraightenLeavesFilledPhoto(t *testing.T) {
	// the cover fills the whole photo: nothing is cropped
	q := [4]pt{{-5, -5}, {805, -5}, {805, 1005}, {-5, 1005}}
	out, err := Straighten(coverPhoto(t, q, 800, 1000))
	if err == nil {
		img, _ := Decode(out)
		if b := img.Bounds(); b.Dx() != 800 || b.Dy() != 1000 {
			t.Fatalf("filled photo cropped to %v", b)
		}
	} else if !errors.Is(err, ErrNoEdges) {
		t.Fatal(err)
	}
	// a well-lit neutral photo without a cover: nothing to offer
	if _, err := Straighten(greyRamp(t)); !errors.Is(err, ErrNoEdges) {
		t.Fatalf("good photo: err = %v, want ErrNoEdges", err)
	}
}

// greyRamp is a neutral photo using the whole tonal range.
func greyRamp(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 600, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 600; x++ {
			v := uint8(x * 255 / 599)
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	b, err := EncodeJPEG(img, 95)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A dim photo with a yellow cast comes out brighter and nearer neutral;
// a good one is left alone.
func TestEnhance(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			v := float64(x) / 199 // paper on the right, print on the left
			img.SetRGBA(x, y, color.RGBA{uint8(20 + 150*v), uint8(18 + 135*v), uint8(10 + 95*v), 255})
		}
	}
	mean := func() (r, g, b float64) {
		for i := 0; i < len(img.Pix); i += 4 {
			r += float64(img.Pix[i])
			g += float64(img.Pix[i+1])
			b += float64(img.Pix[i+2])
		}
		n := float64(len(img.Pix) / 4)
		return r / n, g / n, b / n
	}
	r0, g0, b0 := mean()
	if d := Enhance(img); d < 10 {
		t.Fatalf("change %.1f, want a visible one", d)
	}
	r1, g1, b1 := mean()
	if r1+g1+b1 <= r0+g0+b0 {
		t.Fatalf("not brighter: %.0f -> %.0f", r0+g0+b0, r1+g1+b1)
	}
	if r1/b1 >= r0/b0 {
		t.Fatalf("cast not reduced: r/b %.2f -> %.2f", r0/b0, r1/b1)
	}

	ok := image.NewRGBA(image.Rect(0, 0, 256, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 256; x++ {
			ok.SetRGBA(x, y, color.RGBA{uint8(x), uint8(x), uint8(x), 255})
		}
	}
	if d := Enhance(ok); d > 1 {
		t.Fatalf("good photo changed by %.1f", d)
	}
}
