package recognition

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
	"golang.org/x/image/draw"
)

// synthPhoto draws an EAN-13 of barcode width bw into a w×h "photo", rotated
// by deg, blurred by scaling down and up, with noise and uneven light.
func synthPhoto(t testing.TB, code string, w, h, bw int, deg float64, blur int, seed int64) image.Image {
	enc, err := oned.NewEAN13Writer().Encode(code, gozxing.BarcodeFormat_EAN_13, bw, bw/2, nil)
	if err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewSource(seed))
	img := image.NewGray(image.Rect(0, 0, w, h))
	cx, cy := float64(w)*0.55, float64(h)*0.6
	s, c := math.Sin(deg*math.Pi/180), math.Cos(deg*math.Pi/180)
	ew, eh := enc.GetWidth(), enc.GetHeight()
	for y := range h {
		for x := range w {
			// paper with light gradient
			v := 200 + 40*float64(x)/float64(w) - 30*float64(y)/float64(h)
			dx, dy := float64(x)-cx, float64(y)-cy
			u := c*dx + s*dy + float64(ew)/2
			vv := -s*dx + c*dy + float64(eh)/2
			if u >= 0 && vv >= 0 && int(u) < ew && int(vv) < eh && enc.Get(int(u), int(vv)) {
				v = 40
			}
			v += rnd.NormFloat64() * 12
			img.SetGray(x, y, color.Gray{uint8(math.Max(0, math.Min(255, v)))})
		}
	}
	if blur > 1 {
		small := image.NewGray(image.Rect(0, 0, w/blur, h/blur))
		draw.ApproxBiLinear.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
		out := image.NewGray(img.Bounds())
		draw.BiLinear.Scale(out, out.Bounds(), small, small.Bounds(), draw.Src, nil)
		return out
	}
	return img
}

func TestSynthPhotos(t *testing.T) {
	code := "9788370208486"
	ok, n := 0, 0
	for i, tc := range []struct {
		bw   int
		deg  float64
		blur int
	}{{500, 0, 1}, {350, 0, 2}, {300, 4, 2}, {250, -6, 2}, {400, 90, 2}, {300, 88, 2}, {220, 0, 2}, {500, 180, 2}, {350, 12, 2}, {300, 0, 3}} {
		img := synthPhoto(t, code, 2000, 1500, tc.bw, tc.deg, tc.blur, int64(i))
		f, found := DecodeBarcode(img)
		n++
		if found && f.Code == code {
			ok++
		} else {
			t.Logf("miss: %+v", tc)
		}
	}
	t.Logf("decoded %d/%d", ok, n)
	if ok < 8 {
		t.Errorf("decoded only %d/%d synthetic photos", ok, n)
	}
}
