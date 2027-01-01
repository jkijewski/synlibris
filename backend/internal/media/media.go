// Package media stores covers and photos in the shared folder: re-encoded as
// JPEG (which drops EXIF and GPS), with a thumbnail, decoded with pixel limits
// (LKP-130, NFR-060, ADD-120).
package media

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // decoders
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Limits (NFR-060).
const (
	MaxPhotoBytes = 15 << 20
	MaxPixels     = 50_000_000
	// MaxDecodeBytes limits the memory one picture may take while it is read:
	// 50 megapixels as an ordinary JPEG or 8-bit PNG, less for formats that
	// need more memory per pixel (progressive JPEG, 16-bit PNG).
	MaxDecodeBytes = 210 << 20
	// MaxSide is the longest side a decoded picture keeps: more than any
	// stored cover (CoverMax) needs, and cheap to work with.
	MaxSide  = 2400
	CoverMax = 1600
	ThumbMax = 320
)

// ErrNotImage is returned for data that is not a usable image.
var ErrNotImage = errors.New("not a usable image")

// Store writes covers under <root>/covers/ab/cd/<id>.jpg.
type Store struct{ Root string }

// work lets one picture at a time be decoded and processed (NFR-060): each
// can take a few hundred MB for a moment, and the NAS may have only 2 GB.
var work = make(chan struct{}, 1)

// Begin waits for its turn to work on a picture; call done when the picture
// is finished. Save and Straighten do it themselves.
func Begin(ctx context.Context) (done func(), err error) {
	select {
	case work <- struct{}{}:
		return func() { <-work }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// decodeBytes estimates the memory the decoder needs for a picture.
func decodeBytes(b []byte, format string, cfg image.Config) int64 {
	perPixel := int64(4)
	switch format {
	case "jpeg":
		if progressiveJPEG(b) {
			perPixel = 15 // three components of 32-bit coefficients and the pixels
		}
	case "png":
		if cfg.ColorModel == color.RGBA64Model || cfg.ColorModel == color.NRGBA64Model {
			perPixel = 8
		}
	}
	return int64(cfg.Width) * int64(cfg.Height) * perPixel
}

// Decode reads an image with pixel and memory limits, scales it down to at
// most MaxSide and applies the EXIF orientation.
func Decode(b []byte) (image.Image, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, ErrNotImage
	}
	if cfg.Width*cfg.Height > MaxPixels || cfg.Width < 1 || cfg.Height < 1 {
		return nil, fmt.Errorf("%w: %dx%d is too large", ErrNotImage, cfg.Width, cfg.Height)
	}
	if decodeBytes(b, format, cfg) > MaxDecodeBytes {
		return nil, fmt.Errorf("%w: %dx%d %s needs too much memory", ErrNotImage, cfg.Width, cfg.Height, format)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ErrNotImage
	}
	return orient(shrink(img, MaxSide), exifOrientation(b)), nil
}

// shrink scales a large picture down in steps of at most one half, each the
// mean of its pixels. Unlike Resize's CatmullRom it needs no memory besides
// the smaller picture.
func shrink(img image.Image, side int) image.Image {
	for {
		b := img.Bounds()
		long := max(b.Dx(), b.Dy())
		if long <= side {
			return img
		}
		next := max(side, (long+1)/2)
		dst := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*next/long), max(1, b.Dy()*next/long)))
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
		img = dst
	}
}

// Resize scales img so its long side is at most max.
func Resize(img image.Image, max int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
		return dst
	}
	if w >= h {
		h, w = h*max/w, max
	} else {
		w, h = w*max/h, max
	}
	dst := image.NewRGBA(image.Rect(0, 0, max1(w), max1(h)))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

func max1(x int) int {
	if x < 1 {
		return 1
	}
	return x
}

// EncodeJPEG writes a JPEG without metadata.
func EncodeJPEG(img image.Image, q int) ([]byte, error) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q})
	return buf.Bytes(), err
}

// Save stores image bytes as a cover and thumbnail; it returns the relative path.
func (s *Store) Save(b []byte) (string, error) {
	done, err := Begin(context.Background())
	if err != nil {
		return "", err
	}
	defer done()
	img, err := Decode(b)
	if err != nil {
		return "", err
	}
	bd := img.Bounds()
	if bd.Dx() < 40 || bd.Dy() < 40 {
		return "", fmt.Errorf("%w: placeholder-sized image", ErrNotImage)
	}
	id := platform.NewID()
	rel := filepath.Join("covers", id[len(id)-2:], id[len(id)-4:len(id)-2], id+".jpg")
	abs := filepath.Join(s.Root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		return "", err
	}
	full, err := EncodeJPEG(Resize(img, CoverMax), 85)
	if err != nil {
		return "", err
	}
	thumb, err := EncodeJPEG(Resize(img, ThumbMax), 80)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, full, 0o640); err != nil {
		return "", err
	}
	if err := os.WriteFile(thumbPath(abs), thumb, 0o640); err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func thumbPath(p string) string { return strings.TrimSuffix(p, ".jpg") + "_t.jpg" }

// Path returns the absolute path of a stored cover (thumb or full); it refuses
// anything outside the covers folder.
func (s *Store) Path(rel string, thumb bool) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if !strings.HasPrefix(clean, "covers"+string(filepath.Separator)) || strings.Contains(clean, "..") {
		return "", errors.New("bad cover path")
	}
	p := filepath.Join(s.Root, clean)
	if thumb {
		p = thumbPath(p)
	}
	return p, nil
}

// Remove deletes a stored cover and its thumbnail (a cached cover whose time
// is up, LKP-130). A missing file is not an error.
func (s *Store) Remove(rel string) error {
	if rel == "" {
		return nil
	}
	p, err := s.Path(rel, false)
	if err != nil {
		return err
	}
	for _, f := range []string{p, thumbPath(p)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// ErrVectorPDF: the PDF draws the cover with text and shapes and holds no
// picture; SynLibris has no PDF renderer, so such a cover needs a photo.
var ErrVectorPDF = errors.New("the PDF cover is drawn, not a picture")

// ExtractPDFJPEG returns the largest picture embedded in a PDF as JPEG
// bytes: e-ISBN serves covers as one-page PDFs (LKP-130). A JPEG
// (DCTDecode) is returned as it is; a Flate-compressed picture (raw RGB,
// grey or CMYK pixels, with or without PNG predictors) is encoded as JPEG.
// A PDF with no picture gives ErrVectorPDF.
func ExtractPDFJPEG(pdf []byte) ([]byte, error) {
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		return nil, errors.New("not a PDF")
	}
	var best []byte
	bestPixels := 0
	for _, im := range pdfImages(pdf) {
		if im.pixels() <= bestPixels {
			continue
		}
		var b []byte
		switch {
		case im.filter == "DCTDecode" && bytes.HasPrefix(im.data, []byte{0xFF, 0xD8}):
			b = im.data
		case im.filter == "FlateDecode":
			var err error
			if b, err = im.flateJPEG(); err != nil {
				continue
			}
		default:
			continue
		}
		best, bestPixels = b, im.pixels()
	}
	if best == nil {
		return nil, ErrVectorPDF
	}
	return best, nil
}

type pdfImage struct {
	filter            string
	width, height     int
	bits, components  int
	predictor, colors int
	data              []byte
}

func (im pdfImage) pixels() int { return im.width * im.height }

var (
	rePDFObj   = regexp.MustCompile(`(?s)\d+\s+\d+\s+obj\s*<<(.*?)>>\s*stream\r?\n`)
	rePDFInt   = func(key string) *regexp.Regexp { return regexp.MustCompile(`/` + key + `\s*(\d+)`) }
	rePDFWidth = rePDFInt("Width")
	rePDFHigh  = rePDFInt("Height")
	rePDFBits  = rePDFInt("BitsPerComponent")
	rePDFLen   = rePDFInt("Length")
	rePDFPred  = rePDFInt("Predictor")
	rePDFCols  = rePDFInt("Colors")
	rePDFFilt  = regexp.MustCompile(`/Filter\s*\[?\s*/(\w+)`)
)

// pdfImages finds the image XObjects of a PDF (stream objects whose
// dictionary says /Subtype /Image). Images inside object streams cannot
// exist (streams are never compressed into object streams).
func pdfImages(pdf []byte) []pdfImage {
	var out []pdfImage
	for _, m := range rePDFObj.FindAllSubmatchIndex(pdf, -1) {
		dict := pdf[m[2]:m[3]]
		if !regexp.MustCompile(`/Subtype\s*/Image`).Match(dict) || bytes.Contains(dict, []byte("/ImageMask true")) {
			continue
		}
		num := func(re *regexp.Regexp) int {
			if x := re.FindSubmatch(dict); x != nil {
				n, _ := strconv.Atoi(string(x[1]))
				return n
			}
			return 0
		}
		im := pdfImage{width: num(rePDFWidth), height: num(rePDFHigh), bits: num(rePDFBits), predictor: num(rePDFPred), colors: num(rePDFCols)}
		if f := rePDFFilt.FindSubmatch(dict); f != nil {
			im.filter = string(f[1])
		}
		switch {
		case bytes.Contains(dict, []byte("/DeviceCMYK")):
			im.components = 4
		case bytes.Contains(dict, []byte("/DeviceGray")):
			im.components = 1
		case bytes.Contains(dict, []byte("/DeviceRGB")):
			im.components = 3
		}
		start := m[1]
		// the stream's length when it is given directly and ends where
		// "endstream" follows; otherwise (an indirect length "12 0 R", a
		// wrong one) up to the next "endstream"
		n := num(rePDFLen)
		if n <= 0 || start+n > len(pdf) || !bytes.HasPrefix(bytes.TrimLeft(pdf[start+n:], "\r\n "), []byte("endstream")) {
			e := bytes.Index(pdf[start:], []byte("endstream"))
			if e < 0 {
				continue
			}
			n = e
		}
		im.data = bytes.TrimRight(pdf[start:start+n], "\r\n")
		if im.filter == "DCTDecode" && (im.width == 0 || im.height == 0) {
			if c, _, err := image.DecodeConfig(bytes.NewReader(im.data)); err == nil {
				im.width, im.height = c.Width, c.Height
			}
		}
		if im.width > 0 && im.height > 0 && im.width*im.height <= MaxPixels {
			out = append(out, im)
		}
	}
	return out
}

// flateJPEG decodes a Flate-compressed picture and encodes it as JPEG.
func (im pdfImage) flateJPEG() ([]byte, error) {
	done, err := Begin(context.Background())
	if err != nil {
		return nil, err
	}
	defer done()
	img, err := im.decodeFlate()
	if err != nil {
		return nil, err
	}
	return EncodeJPEG(img, 90)
}

// decodeFlate turns a Flate-compressed picture into an image: 8 bits per
// component, grey, RGB or CMYK (a colour space by reference, such as
// ICCBased, is told by the size of the pixel data).
func (im pdfImage) decodeFlate() (image.Image, error) {
	if im.bits != 8 {
		return nil, ErrNotImage
	}
	// the unpacked data and the picture made of it are in memory together
	if int64(im.width)*int64(im.height)*8 > MaxDecodeBytes {
		return nil, ErrNotImage
	}
	zr, err := zlib.NewReader(bytes.NewReader(im.data))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(zr, (int64(im.width)*4+1)*int64(im.height)))
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	w, h := im.width, im.height
	comp := im.components
	png := im.predictor >= 10
	if comp == 0 {
		row := len(raw) / h
		if png {
			row--
		}
		comp = row / w
	}
	if comp != 1 && comp != 3 && comp != 4 {
		return nil, ErrNotImage
	}
	stride := w * comp
	if png {
		if raw, err = unpredictPNG(raw, stride, comp, h); err != nil {
			return nil, err
		}
	}
	if len(raw) < stride*h {
		return nil, ErrNotImage
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			p := raw[y*stride+x*comp:]
			var r, g, b uint8
			switch comp {
			case 1:
				r, g, b = p[0], p[0], p[0]
			case 3:
				r, g, b = p[0], p[1], p[2]
			case 4: // CMYK
				k := 255 - int(p[3])
				r, g, b = uint8((255-int(p[0]))*k/255), uint8((255-int(p[1]))*k/255), uint8((255-int(p[2]))*k/255)
			}
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = r, g, b, 255
		}
	}
	return img, nil
}

// unpredictPNG undoes the PNG row filters (PDF predictors 10–15).
func unpredictPNG(raw []byte, stride, bpp, rows int) ([]byte, error) {
	out := make([]byte, stride*rows)
	prev := make([]byte, stride)
	for y := range rows {
		in := (stride + 1) * y
		if in+stride+1 > len(raw) {
			return nil, ErrNotImage
		}
		ft, cur := raw[in], raw[in+1:in+1+stride]
		row := out[y*stride : (y+1)*stride]
		for i := range stride {
			var a, c int
			if i >= bpp {
				a, c = int(row[i-bpp]), int(prev[i-bpp])
			}
			b := int(prev[i])
			x := int(cur[i])
			switch ft {
			case 0:
			case 1:
				x += a
			case 2:
				x += b
			case 3:
				x += (a + b) / 2
			case 4:
				pa, pb, pc := abs(b-c), abs(a-c), abs(a+b-2*c)
				switch {
				case pa <= pb && pa <= pc:
					x += a
				case pb <= pc:
					x += b
				default:
					x += c
				}
			default:
				return nil, ErrNotImage
			}
			row[i] = byte(x)
		}
		prev = row
	}
	return out, nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Download fetches one cover URL with the allow-listed client.
func Download(ctx context.Context, c *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, platform.WithoutURL(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxPhotoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxPhotoBytes {
		return nil, errors.New("cover too large")
	}
	if bytes.HasPrefix(b, []byte("%PDF")) {
		return ExtractPDFJPEG(b)
	}
	return b, nil
}

// LongSide returns the long side in pixels of a stored cover, or 0 when the
// file can't be read.
func (s *Store) LongSide(rel string) int {
	p, err := s.Path(rel, false)
	if err != nil {
		return 0
	}
	f, err := os.Open(p)
	if err != nil {
		return 0
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0
	}
	return max(cfg.Width, cfg.Height)
}

// PxOf returns the long side in pixels of an image as it will be stored
// (at most CoverMax), or 0 when it can't be read.
func PxOf(b []byte) int {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return 0
	}
	return min(max(cfg.Width, cfg.Height), CoverMax)
}
