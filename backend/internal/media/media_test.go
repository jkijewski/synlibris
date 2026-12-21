package media

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"strconv"
	"testing"
)

func testJPEG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 100, 255})
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, nil)
	return b.Bytes()
}

// withGPSExif inserts an APP1 segment holding orientation 6 and a fake GPS marker.
func withGPSExif(j []byte) []byte {
	var t bytes.Buffer
	t.WriteString("MM\x00\x2a")
	binary.Write(&t, binary.BigEndian, uint32(8))
	binary.Write(&t, binary.BigEndian, uint16(2))
	// Orientation = 6
	binary.Write(&t, binary.BigEndian, []uint16{0x0112, 3})
	binary.Write(&t, binary.BigEndian, uint32(1))
	binary.Write(&t, binary.BigEndian, []uint16{6, 0})
	// GPS IFD pointer (value unused)
	binary.Write(&t, binary.BigEndian, []uint16{0x8825, 4})
	binary.Write(&t, binary.BigEndian, uint32(1))
	binary.Write(&t, binary.BigEndian, uint32(0))
	t.WriteString("GPSLatitude 54.5")
	seg := append([]byte("Exif\x00\x00"), t.Bytes()...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(seg)+2))
	out := append([]byte{}, j[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, j[2:]...)
}

// spec: NFR-060, ADD-120
func TestSaveStripsExifAndRotates(t *testing.T) {
	s := &Store{Root: t.TempDir()}
	in := withGPSExif(testJPEG(200, 100))
	if exifOrientation(in) != 6 {
		t.Fatal("test EXIF not readable")
	}
	rel, err := s.Save(in)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.Path(rel, false)
	out, _ := os.ReadFile(p)
	if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("GPS")) {
		t.Error("EXIF kept")
	}
	cfg, _ := jpeg.DecodeConfig(bytes.NewReader(out))
	if cfg.Width != 100 || cfg.Height != 200 {
		t.Errorf("not rotated: %dx%d", cfg.Width, cfg.Height)
	}
	tp, _ := s.Path(rel, true)
	if _, err := os.Stat(tp); err != nil {
		t.Error("no thumbnail")
	}
	if _, err := s.Path("../../etc/passwd", false); err == nil {
		t.Error("path traversal accepted")
	}
}

// spec: LKP-130
func TestExtractPDFJPEG(t *testing.T) {
	j := testJPEG(60, 80)
	pdf := []byte("%PDF-1.4\n1 0 obj\n<< /Type /XObject /Subtype /Image /Filter /DCTDecode /Length 1 >>\nstream\r\n")
	pdf = append(pdf, j...)
	pdf = append(pdf, []byte("\r\nendstream\nendobj\n%%EOF")...)
	got, err := ExtractPDFJPEG(pdf)
	if err != nil || !bytes.Equal(got, j) {
		t.Fatalf("%v", err)
	}
}

func TestPixelLimit(t *testing.T) {
	// a PNG header claiming 10000x10000 pixels
	var b bytes.Buffer
	b.Write([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"))
	binary.Write(&b, binary.BigEndian, []uint32{10000, 10000})
	b.Write([]byte{8, 2, 0, 0, 0, 0, 0, 0, 0})
	if _, err := Decode(b.Bytes()); err == nil {
		t.Error("100 MP image accepted")
	}
}

// spec: LKP-130 — e-ISBN covers: a Flate-compressed RGB picture with PNG
// predictors becomes a JPEG; the largest picture wins; a drawn (vector) PDF
// gives ErrVectorPDF.
func TestExtractPDFFlate(t *testing.T) {
	w, h := 40, 30
	var raw bytes.Buffer
	for y := range h {
		raw.WriteByte(2) // PNG "up" filter
		for x := range w {
			if y == 0 {
				raw.Write([]byte{byte(200), byte(x), 10})
			} else {
				raw.Write([]byte{0, 0, 0}) // same as the row above
			}
		}
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(raw.Bytes())
	zw.Close()
	small := testJPEG(10, 10)
	pdf := []byte("%PDF-1.3\n5 0 obj\n<</Subtype/Image/Width 10/Height 10/BitsPerComponent 8/ColorSpace/DeviceRGB/Filter/DCTDecode/Length " + strconv.Itoa(len(small)) + ">>stream\n")
	pdf = append(pdf, small...)
	pdf = append(pdf, "\nendstream\nendobj\n6 0 obj\n<</BitsPerComponent 8/ColorSpace 7 0 R/DecodeParms<</Colors 3/Columns 40/Predictor 15>>/Filter/FlateDecode/Height 30/Length 9 0 R/Subtype/Image/Type/XObject/Width 40>>stream\r\n"...)
	pdf = append(pdf, z.Bytes()...)
	pdf = append(pdf, "\r\nendstream\nendobj\n%%EOF"...)
	got, err := ExtractPDFJPEG(pdf)
	if err != nil {
		t.Fatal(err)
	}
	img, err := Decode(got)
	if err != nil || img.Bounds().Dx() != 40 || img.Bounds().Dy() != 30 {
		t.Fatalf("image %v %v", err, img)
	}
	r, g, _, _ := img.At(20, 29).RGBA()
	if r>>8 < 180 || g>>8 > 40 {
		t.Errorf("colour at (20,29): %d %d", r>>8, g>>8)
	}
	vector := []byte("%PDF-1.3\n4 0 obj\n<</Filter/FlateDecode/Length 3>>stream\nabc\nendstream\nendobj\n%%EOF")
	if _, err := ExtractPDFJPEG(vector); !errors.Is(err, ErrVectorPDF) {
		t.Errorf("vector PDF: %v", err)
	}
}
