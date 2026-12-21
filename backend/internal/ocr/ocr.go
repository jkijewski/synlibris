// Package ocr reads text from photos on the NAS (ADD-070, ADD-080) with the
// PaddleOCR PP-OCRv5 mobile models (Apache 2.0): DB text detection, then
// CTC text recognition per line. The models run in a small pure-Go ONNX
// interpreter, so no native library is installed and nothing phones home.
package ocr

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Model files, relative to the models directory.
const (
	DetFile  = "PP-OCRv5_mobile_det/inference.onnx"
	RecFile  = "latin_PP-OCRv5_mobile_rec/inference.onnx"
	DictFile = "latin_PP-OCRv5_mobile_rec/inference.yml"
)

// Line is one recognized line of text with its box in photo pixels.
type Line struct {
	Text       string
	Confidence float32
	X, Y, W, H int
}

// Engine holds the loaded models.
type Engine struct {
	det, rec *Model
	chars    []string
	// MaxSide is the long side the photo is scaled to for detection.
	MaxSide int
	// MaxLines limits recognition work on a page full of text.
	MaxLines int
}

// Load reads the models from dir; an error means OCR stays off.
func Load(dir string) (*Engine, error) {
	read := func(p string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, p)) }
	db, err := read(DetFile)
	if err != nil {
		return nil, err
	}
	rb, err := read(RecFile)
	if err != nil {
		return nil, err
	}
	yb, err := read(DictFile)
	if err != nil {
		return nil, err
	}
	det, err := LoadModel(db)
	if err != nil {
		return nil, fmt.Errorf("detection model: %w", err)
	}
	rec, err := LoadModel(rb)
	if err != nil {
		return nil, fmt.Errorf("recognition model: %w", err)
	}
	chars, err := parseDict(yb)
	if err != nil {
		return nil, err
	}
	return &Engine{det: det, rec: rec, chars: chars, MaxSide: 960, MaxLines: 60}, nil
}

// parseDict reads PostProcess.character_dict from the model's inference.yml.
func parseDict(b []byte) ([]string, error) {
	var out []string
	in := false
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if strings.TrimSpace(l) == "character_dict:" {
			in = true
			continue
		}
		if !in {
			continue
		}
		if !strings.HasPrefix(l, "  - ") {
			break
		}
		v := l[4:]
		switch {
		case len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'':
			v = strings.ReplaceAll(v[1:len(v)-1], "''", "'")
		case len(v) >= 2 && v[0] == '"':
			u, err := strconv.Unquote(v)
			if err != nil {
				return nil, fmt.Errorf("dictionary entry %s: %w", v, err)
			}
			v = u
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, errors.New("no character_dict in the model's inference.yml")
	}
	return append(out, " "), nil // PaddleOCR adds the space last
}

// Recognize finds text lines on the photo, top to bottom.
func (e *Engine) Recognize(ctx context.Context, img image.Image) ([]Line, error) {
	px := newPixels(img)
	boxes, err := e.detect(px)
	if err != nil {
		return nil, err
	}
	// the biggest boxes first when there is too much text
	if len(boxes) > e.MaxLines {
		sort.Slice(boxes, func(i, j int) bool { return boxes[i].w*boxes[i].h > boxes[j].w*boxes[j].h })
		boxes = boxes[:e.MaxLines]
	}
	var lines []Line
	for _, b := range boxes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		text, conf, err := e.read(px, b)
		if err != nil {
			return nil, err
		}
		text = strings.TrimSpace(text)
		if text == "" || conf < 0.5 {
			continue
		}
		x0, y0, x1, y1 := b.bounds()
		lines = append(lines, Line{Text: text, Confidence: conf, X: int(x0), Y: int(y0), W: int(x1 - x0), H: int(y1 - y0)})
	}
	// reading order: rows (centres within half a line height), then left to right
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		ca, cb := a.Y+a.H/2, b.Y+b.H/2
		if abs(ca-cb) < min(a.H, b.H)/2 {
			return a.X < b.X
		}
		return ca < cb
	})
	return lines, nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// pixels is the photo as BGR floats in 0..255 (the models were trained on BGR).
type pixels struct {
	w, h int
	bgr  []float32 // h×w×3
}

func newPixels(img image.Image) *pixels {
	b := img.Bounds()
	p := &pixels{w: b.Dx(), h: b.Dy(), bgr: make([]float32, b.Dx()*b.Dy()*3)}
	parallel(p.h, func(lo, hi int) {
		for y := lo; y < hi; y++ {
			for x := 0; x < p.w; x++ {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				i := (y*p.w + x) * 3
				p.bgr[i], p.bgr[i+1], p.bgr[i+2] = float32(bl>>8), float32(g>>8), float32(r>>8)
			}
		}
	})
	return p
}

// sample returns the bilinear BGR value at (x, y), clamped to the edges.
func (p *pixels) sample(x, y float64) (b, g, r float32) {
	x = math.Max(0, math.Min(x, float64(p.w-1)))
	y = math.Max(0, math.Min(y, float64(p.h-1)))
	x0, y0 := int(x), int(y)
	x1, y1 := min(x0+1, p.w-1), min(y0+1, p.h-1)
	fx, fy := float32(x-float64(x0)), float32(y-float64(y0))
	at := func(xx, yy, c int) float32 { return p.bgr[(yy*p.w+xx)*3+c] }
	ch := func(c int) float32 {
		top := at(x0, y0, c)*(1-fx) + at(x1, y0, c)*fx
		bot := at(x0, y1, c)*(1-fx) + at(x1, y1, c)*fx
		return top*(1-fy) + bot*fy
	}
	return ch(0), ch(1), ch(2)
}

// rbox is a rotated rectangle: centre, size along u (reading direction) and
// v (down), u = (cos a, sin a).
type rbox struct {
	cx, cy, w, h, a float64
}

func (b rbox) corners() [4][2]float64 {
	ux, uy := math.Cos(b.a), math.Sin(b.a)
	vx, vy := -uy, ux
	hw, hh := b.w/2, b.h/2
	return [4][2]float64{
		{b.cx - hw*ux - hh*vx, b.cy - hw*uy - hh*vy},
		{b.cx + hw*ux - hh*vx, b.cy + hw*uy - hh*vy},
		{b.cx + hw*ux + hh*vx, b.cy + hw*uy + hh*vy},
		{b.cx - hw*ux + hh*vx, b.cy - hw*uy + hh*vy},
	}
}

func (b rbox) bounds() (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range b.corners() {
		x0, y0 = math.Min(x0, c[0]), math.Min(y0, c[1])
		x1, y1 = math.Max(x1, c[0]), math.Max(y1, c[1])
	}
	return
}

// detect runs DB text detection and returns line boxes in photo pixels.
func (e *Engine) detect(px *pixels) ([]rbox, error) {
	r := float64(e.MaxSide) / float64(max(px.w, px.h))
	r = math.Min(r, 1.5)
	nw := max(32, int(math.Round(float64(px.w)*r/32))*32)
	nh := max(32, int(math.Round(float64(px.h)*r/32))*32)
	x := newF(1, 3, nh, nw)
	mean := [3]float32{0.485, 0.456, 0.406}
	std := [3]float32{0.229, 0.224, 0.225}
	sx, sy := float64(px.w)/float64(nw), float64(px.h)/float64(nh)
	parallel(nh, func(lo, hi int) {
		for yy := lo; yy < hi; yy++ {
			for xx := range nw {
				b, g, rr := px.sample((float64(xx)+0.5)*sx-0.5, (float64(yy)+0.5)*sy-0.5)
				v := [3]float32{b, g, rr}
				for c := range 3 {
					x.F[(c*nh+yy)*nw+xx] = (v[c]/255 - mean[c]) / std[c]
				}
			}
		}
	})
	out, err := e.det.Run(x)
	if err != nil {
		return nil, err
	}
	prob := out.F // 1×1×nh×nw
	boxes := dbBoxes(prob, nw, nh, 0.3, 0.6, 1.5)
	for i := range boxes {
		boxes[i].cx *= sx
		boxes[i].cy *= sy
		// non-uniform scale: rescale the size along the box axes
		ux, uy := math.Cos(boxes[i].a), math.Sin(boxes[i].a)
		boxes[i].w *= math.Hypot(ux*sx, uy*sy)
		boxes[i].h *= math.Hypot(-uy*sx, ux*sy)
		boxes[i].a = math.Atan2(uy*sy, ux*sx)
	}
	return boxes, nil
}

// read recognizes the text in one box.
func (e *Engine) read(px *pixels, b rbox) (string, float32, error) {
	if b.h < 2 || b.w < 2 {
		return "", 0, nil
	}
	const H = 48
	W := int(math.Ceil(H * b.w / b.h))
	W = max(16, min(W, 3200))
	x := newF(1, 3, H, W)
	ux, uy := math.Cos(b.a), math.Sin(b.a)
	vx, vy := -uy, ux
	// 2×2 supersampling keeps thin strokes when the crop is reduced
	stepU, stepV := b.w/float64(W), b.h/float64(H)
	parallel(H, func(lo, hi int) {
		for yy := lo; yy < hi; yy++ {
			for xx := 0; xx < W; xx++ {
				var acc [3]float32
				for _, o := range [4][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}} {
					du := (float64(xx)+o[0])*stepU - b.w/2
					dv := (float64(yy)+o[1])*stepV - b.h/2
					bb, g, r := px.sample(b.cx+du*ux+dv*vx, b.cy+du*uy+dv*vy)
					acc[0] += bb
					acc[1] += g
					acc[2] += r
				}
				for c := range 3 {
					x.F[(c*H+yy)*W+xx] = (acc[c]/4/255 - 0.5) / 0.5
				}
			}
		}
	})
	out, err := e.rec.Run(x)
	if err != nil {
		return "", 0, err
	}
	T, C := out.Shape[1], out.Shape[2]
	var sb strings.Builder
	var conf float32
	n, last := 0, 0
	for t := range T {
		row := out.F[t*C : (t+1)*C]
		k := 0
		for j, v := range row {
			if v > row[k] {
				k = j
			}
		}
		if k != 0 && k != last && k-1 < len(e.chars) {
			sb.WriteString(e.chars[k-1])
			conf += row[k]
			n++
		}
		last = k
	}
	if n == 0 {
		return "", 0, nil
	}
	return sb.String(), conf / float32(n), nil
}
