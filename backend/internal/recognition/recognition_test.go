package recognition

import (
	"context"
	"image"
	"image/color"
	"reflect"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
)

// spec: ADD-080
func TestExtractCodes(t *testing.T) {
	cases := map[string][]string{
		"ISBN 83-08-00012-6":                         {"9788308000120"},
		"ISBN: 978-83-8196-246-9 (oprawa twarda)":    {"9788381962469"},
		"ISBN 83:O8-OOO12-6":                         {"9788308000120"}, // colons and O for 0
		"ISBN 83-08-00012-5":                         nil,               // wrong check digit
		"ISBN 978-83-8196-246-9\nISBN 83-08-00012-6": {"9788381962469", "9788308000120"},
		"ISSN 0317-8471":                             {"03178471"},
	}
	for in, want := range cases {
		if got := ExtractCodes(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}

func barcodeImage(t *testing.T, code string) image.Image {
	m, err := oned.NewEAN13Writer().Encode(code, gozxing.BarcodeFormat_EAN_13, 400, 120, nil)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewGray(image.Rect(0, 0, 440, 160))
	for y := range 160 {
		for x := range 440 {
			img.SetGray(x, y, color.Gray{255})
		}
	}
	for y := 0; y < m.GetHeight(); y++ {
		for x := 0; x < m.GetWidth(); x++ {
			if m.Get(x, y) {
				img.SetGray(x+20, y+20, color.Gray{0})
			}
		}
	}
	return img
}

type noOCR struct{ called bool }

func (n *noOCR) Recognize(context.Context, image.Image) ([]Line, error) {
	n.called = true
	return nil, nil
}

// spec: ADD-080, ADD-110
func TestClassifyBarcodeWithoutOCR(t *testing.T) {
	ocr := &noOCR{}
	r := &Recognizer{OCR: ocr}
	res := r.Classify(context.Background(), barcodeImage(t, "9788381962469"))
	if res.Kind != "barcode" || res.Codes[0].Code != "9788381962469" || res.Codes[0].Box == nil || ocr.called {
		t.Fatalf("%+v ocr=%v", res, ocr.called)
	}
	blank := image.NewGray(image.Rect(0, 0, 100, 100))
	res = r.Classify(context.Background(), blank)
	if res.Kind != "none" || res.Hint == "" || len(res.Codes) != 0 {
		t.Fatalf("%+v", res)
	}
}
