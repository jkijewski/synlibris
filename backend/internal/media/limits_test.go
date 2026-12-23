package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
	"time"
)

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDecodeScalesDownLargePictures(t *testing.T) { // NFR-060
	src := image.NewGray(image.Rect(0, 0, 6000, 3000))
	for y := range 3000 {
		for x := 3000; x < 6000; x++ {
			src.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	img, err := Decode(pngOf(t, src))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != MaxSide || b.Dy() != MaxSide/2 {
		t.Fatalf("size %v", b)
	}
	if l, _, _, _ := img.At(100, 600).RGBA(); l > 0x0300 {
		t.Errorf("left half %x, want black", l)
	}
	if r, _, _, _ := img.At(2300, 600).RGBA(); r < 0xfc00 {
		t.Errorf("right half %x, want white", r)
	}
}

func TestDecodeRefusesCostlyPictures(t *testing.T) { // NFR-060
	// 36 megapixels: fine at 1 byte per pixel, too much at 8
	deep := pngOf(t, image.NewNRGBA64(image.Rect(0, 0, 6000, 6000)))
	if _, err := Decode(deep); !errors.Is(err, ErrNotImage) {
		t.Errorf("16-bit colour PNG of 36 megapixels: %v", err)
	}
	// a progressive JPEG header: the limit is checked before decoding
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 5000, 5000)), nil); err != nil {
		t.Fatal(err)
	}
	if progressiveJPEG(b.Bytes()) {
		t.Error("baseline JPEG taken for a progressive one")
	}
	if _, err := Decode(b.Bytes()); err != nil {
		t.Errorf("baseline JPEG of 25 megapixels: %v", err)
	}
	prog := bytes.Replace(b.Bytes(), []byte{0xFF, 0xC0}, []byte{0xFF, 0xC2}, 1)
	if !progressiveJPEG(prog) {
		t.Fatal("progressive JPEG not recognised")
	}
	if _, err := Decode(prog); !errors.Is(err, ErrNotImage) {
		t.Errorf("progressive JPEG of 25 megapixels: %v", err)
	}
}

func TestOnePictureAtATime(t *testing.T) { // NFR-060
	done, err := Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := Begin(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a second picture got its turn: %v", err)
	}
	done()
	again, err := Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	again()
}
