package ocr

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"
)

func readF32(t *testing.T, p string) []float32 {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Skip(err)
	}
	f := make([]float32, len(b)/4)
	for i := range f {
		f[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return f
}

func cmpModel(t *testing.T, model, in, want string, shape ...int) {
	mb, err := os.ReadFile(model)
	if err != nil {
		t.Skip(err)
	}
	m, err := LoadModel(mb)
	if err != nil {
		t.Fatal(err)
	}
	x := &Tensor{Shape: shape, F: readF32(t, in)}
	start := time.Now()
	out, err := m.Run(x)
	if err != nil {
		t.Fatal(err)
	}
	exp := readF32(t, want)
	if len(out.F) != len(exp) {
		t.Fatalf("out %v (%d) want %d", out.Shape, len(out.F), len(exp))
	}
	var md float64
	for i := range exp {
		md = math.Max(md, math.Abs(float64(out.F[i]-exp[i])))
	}
	t.Logf("%s: shape %v, max diff %g, %v", model, out.Shape, md, time.Since(start))
	if md > 1e-3 {
		t.Errorf("max diff %g", md)
	}
}

// Reference outputs come from onnxruntime in a developer environment
// (OCR_REF dir with det_in.f32 etc.); skipped when absent.
func TestDetAgainstReference(t *testing.T) {
	cmpModel(t, "/work/ocr/models/PP-OCRv5_mobile_det_onnx/inference.onnx", "/work/ocr/ref/det_in.f32", "/work/ocr/ref/det_out.f32", 1, 3, 640, 480)
}

func TestRecAgainstReference(t *testing.T) {
	cmpModel(t, "/work/ocr/models/latin_PP-OCRv5_mobile_rec_onnx/inference.onnx", "/work/ocr/ref/rec_in.f32", "/work/ocr/ref/rec_out.f32", 1, 3, 48, 240)
}
