package qr

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestRoundTrip(t *testing.T) {
	b, err := PNG(`{"v":1,"url":"https://nas.example:8787","code":"abc"}`, 300)
	if err != nil {
		t.Fatal(err)
	}
	img, _ := png.Decode(bytes.NewReader(b))
	bmp, _ := gozxing.NewBinaryBitmapFromImage(img)
	r, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
	if err != nil || r.GetText() != `{"v":1,"url":"https://nas.example:8787","code":"abc"}` {
		t.Fatalf("%v %v", err, r)
	}
}
