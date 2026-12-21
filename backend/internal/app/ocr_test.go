package app

import (
	"context"
	"image"
	_ "image/jpeg"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/recognition"
)

// TestRecognizePipeline runs the whole photo pipeline (barcode, OCR, ISBN,
// cover text) with the real models; skipped when they are not fetched.
func TestRecognizePipeline(t *testing.T) {
	dir := os.Getenv("SYNLIBRIS_MODELS")
	if dir == "" {
		dir = "../../../ocr/models"
	}
	t.Setenv("SYNLIBRIS_MODELS", dir)
	eng := newOCR(ModelsDir(), slog.New(slog.DiscardHandler))
	if eng == nil {
		t.Skip("OCR models not fetched (ocr/fetch-models.sh)")
	}
	// the result matters here, not the speed: under -race on a shared CI
	// runner one photo can take longer than the 45 s production limit
	r := &recognition.Recognizer{OCR: eng, OCRTimeout: 10 * time.Minute}
	load := func(name string) image.Image {
		f, err := os.Open(filepath.Join("..", "ocr", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	res := r.Classify(context.Background(), load("synthetic_copyright.jpg"))
	if res.Kind != "isbn" || len(res.Codes) != 1 || res.Codes[0].Code != "9788370208486" {
		t.Fatalf("copyright page: %+v", res)
	}
	res = r.Classify(context.Background(), load("synthetic_cover.jpg"))
	if res.Kind != "cover" || len(res.Text) < 2 || res.Text[0] != "Żeglowanie w trudnych warunkach" || res.Text[1] != "Peter Bruce" {
		t.Fatalf("cover: %+v", res)
	}
}
