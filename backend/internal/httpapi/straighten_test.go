package httpapi

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"golang.org/x/image/draw"
)

// tiltedCover draws a rotated red rectangle on grey, as a cover photographed
// on a table.
func tiltedCover(t *testing.T) string {
	t.Helper()
	const w, h = 800, 600
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{120, 120, 120, 255}}, image.Point{}, draw.Src)
	// Parallelogram slightly rotated around the centre.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u := float64(x-400) + 0.12*float64(y-300)
			v := float64(y-300) - 0.12*float64(x-400)
			if u > -180 && u < 180 && v > -230 && v < 230 {
				img.Set(x, y, color.RGBA{200, 30, 30, 255})
			}
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// greyRamp is a well-lit neutral photo: no cover edges, nothing to correct.
func greyRamp(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 600, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 600; x++ {
			v := uint8(x * 255 / 599)
			img.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// ADD-155: the NAS offers a straightened cover without storing anything, or
// answers 204 when it finds no edges and nothing to correct.
func TestStraightenPhoto(t *testing.T) {
	e := newEnv(t)
	tok := e.pairPhone("member", "Ola")
	phone := map[string]string{"Authorization": "Bearer " + tok, "Content-Type": "image/jpeg"}

	rec := e.do(e.appH, "POST", "/api/v1/photos/straighten", tiltedCover(t), phone)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("tilted: %d %s", rec.Code, rec.Header())
	}
	if _, err := jpeg.Decode(bytes.NewReader(rec.Body.Bytes())); err != nil {
		t.Fatalf("answer is not a JPEG: %v", err)
	}
	if rec := e.do(e.appH, "POST", "/api/v1/photos/straighten", greyRamp(t), phone); rec.Code != 204 {
		t.Fatalf("no edges: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do(e.appH, "POST", "/api/v1/photos/straighten", "not a picture", phone); rec.Code != 400 {
		t.Fatalf("not an image: %d %s", rec.Code, rec.Body)
	}
}
