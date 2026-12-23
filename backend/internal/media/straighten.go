package media

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"sort"
)

// ErrNoEdges: Straighten found no cover shape it trusts in the photo and
// the colour and light need no visible correction; the original is used as
// it is (ADD-155).
var ErrNoEdges = errors.New("no cover edges found")

// Straighten finds the cover in a photo (a four-sided shape standing out
// from the background), undoes its perspective and crops the background
// (ADD-155). It works on a small copy to find the corners and samples the
// result from the full photo, then corrects colour cast and light
// (Enhance). It answers ErrNoEdges when the photo has no clear cover shape
// (e.g. the cover already fills it) and needs no visible correction.
func Straighten(b []byte) ([]byte, error) {
	done, err := Begin(context.Background())
	if err != nil {
		return nil, err
	}
	defer done()
	img, err := Decode(b)
	if err != nil {
		return nil, err
	}
	full := Resize(img, MaxSide).(*image.RGBA)
	q, ok := findCover(full)
	var out *image.RGBA
	if ok {
		out = warp(full, q, CoverMax).(*image.RGBA)
	} else {
		out = Resize(full, CoverMax).(*image.RGBA)
	}
	// minChange: below this mean change per channel value the corrected
	// photo looks the same as the original, so there is nothing to offer.
	const minChange = 3
	if Enhance(out) < minChange && !ok {
		return nil, ErrNoEdges
	}
	return EncodeJPEG(out, 90)
}

type pt struct{ x, y float64 }

// detectMax: the long side of the copy the edges are searched on.
const detectMax = 400

// line is rho = x*cos(t) + y*sin(t) in the small copy; border marks a side
// of the photo itself, used when the cover runs off the photo.
type line struct {
	rho, t float64
	border bool
}

// findCover returns the cover's corners (top left, top right, bottom
// right, bottom left) in full's pixels. It looks for straight edges
// (gradient, Hough transform): two roughly horizontal and two roughly
// vertical lines that enclose a large area and whose edge really runs
// along most of each side.
func findCover(full *image.RGBA) ([4]pt, bool) {
	small := Resize(full, detectMax).(*image.RGBA)
	w, h := small.Bounds().Dx(), small.Bounds().Dy()
	if w < 60 || h < 60 {
		return [4]pt{}, false
	}
	scale := float64(full.Bounds().Dx()) / float64(w)
	e := edges(small)
	hs := append(peaks(e, 90, 25), line{rho: 0, t: math.Pi / 2, border: true}, line{rho: float64(h - 1), t: math.Pi / 2, border: true})
	vs := append(peaks(e, 0, 25), line{rho: 0, t: 0, border: true}, line{rho: float64(w - 1), t: 0, border: true})
	img := float64(w * h)
	var best [4]pt
	bestScore := 0.0
	for i, top := range hs {
		for _, bot := range hs[i+1:] {
			for j, left := range vs {
				for _, right := range vs[j+1:] {
					// at least two real edges: a cover running off three sides
					// of the photo leaves too little to go on
					borders := btoi(top.border) + btoi(bot.border) + btoi(left.border) + btoi(right.border)
					if borders > 2 {
						continue
					}
					t, b, l, r := top, bot, left, right
					if at(t, float64(w)/2, true) > at(b, float64(w)/2, true) {
						t, b = b, t
					}
					if at(l, float64(h)/2, false) > at(r, float64(h)/2, false) {
						l, r = r, l
					}
					q, ok := corners(t, b, l, r, w, h)
					if !ok {
						continue
					}
					area := polyArea(q[:])
					if area < 0.15*img || area > 0.97*img || !sane(q) {
						continue
					}
					sides := [4]line{t, r, b, l}
					var sum, real float64
					good := true
					for k := 0; k < 4; k++ {
						c := borderCredit // a side on the photo's edge: no evidence either way
						if !sides[k].border {
							c = support(e, q[k], q[(k+1)%4], k%2 == 1)
							real += c
							if c < 0.4 {
								good = false
								break
							}
						}
						sum += c
					}
					if !good || real/float64(4-borders) < 0.55 || !coverShape(q) {
						continue
					}
					if score := area / img * sum / 4; score > bestScore {
						bestScore, best = score, q
					}
				}
			}
		}
	}
	if bestScore == 0 {
		return [4]pt{}, false
	}
	for i := range best {
		best[i] = pt{best[i].x * scale, best[i].y * scale}
	}
	return best, true
}

// at: where a line crosses x = v (y for horizontal lines) or y = v (x).
func at(l line, v float64, horizontal bool) float64 {
	if horizontal {
		return (l.rho - v*math.Cos(l.t)) / math.Sin(l.t)
	}
	return (l.rho - v*math.Sin(l.t)) / math.Cos(l.t)
}

// borderCredit: how much a side on the photo's own edge counts, against
// a real edge found along a side (0..1).
const borderCredit = 0.3

// coverShape: books, records and films are not much more than twice as
// long as wide (a spine photographed alone is not a cover).
func coverShape(q [4]pt) bool {
	d := func(a, b pt) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }
	w := (d(q[0], q[1]) + d(q[3], q[2])) / 2
	h := (d(q[0], q[3]) + d(q[1], q[2])) / 2
	r := w / h
	return r > 0.45 && r < 2.2
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// edgeMap: strong gradient pixels, split by direction (horizontal edges
// have a mostly vertical gradient).
type edgeMap struct {
	w, h        int
	horiz, vert []bool
	mag         []float64
	gx, gy      []float64
}

func edges(img *image.RGBA) *edgeMap {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	g := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := img.PixOffset(x, y)
			g[y*w+x] = 0.299*float64(img.Pix[o]) + 0.587*float64(img.Pix[o+1]) + 0.114*float64(img.Pix[o+2])
		}
	}
	g = blur(blur(g, w, h), w, h)
	e := &edgeMap{w: w, h: h, horiz: make([]bool, w*h), vert: make([]bool, w*h), mag: make([]float64, w*h), gx: make([]float64, w*h), gy: make([]float64, w*h)}
	var mags []float64
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			gx := (g[i-w+1] + 2*g[i+1] + g[i+w+1]) - (g[i-w-1] + 2*g[i-1] + g[i+w-1])
			gy := (g[i+w-1] + 2*g[i+w] + g[i+w+1]) - (g[i-w-1] + 2*g[i-w] + g[i-w+1])
			e.gx[i], e.gy[i] = gx, gy
			e.mag[i] = math.Hypot(gx, gy)
			mags = append(mags, e.mag[i])
		}
	}
	sort.Float64s(mags)
	t := math.Max(mags[len(mags)*85/100], 40)
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			m := e.mag[i]
			if m < t {
				continue
			}
			ax, ay := math.Abs(e.gx[i]), math.Abs(e.gy[i])
			// thin: keep the local maximum across the edge
			if ay > ax*1.2 && m >= e.mag[i-w] && m >= e.mag[i+w] {
				e.horiz[i] = true
			}
			if ax > ay*1.2 && m >= e.mag[i-1] && m >= e.mag[i+1] {
				e.vert[i] = true
			}
		}
	}
	return e
}

func blur(g []float64, w, h int) []float64 {
	t := make([]float64, len(g))
	o := make([]float64, len(g))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a, b := max(x-1, 0), min(x+1, w-1)
			t[y*w+x] = (g[y*w+a] + 2*g[y*w+x] + g[y*w+b]) / 4
		}
	}
	for y := 0; y < h; y++ {
		a, b := max(y-1, 0), min(y+1, h-1)
		for x := 0; x < w; x++ {
			o[y*w+x] = (t[a*w+x] + 2*t[y*w+x] + t[b*w+x]) / 4
		}
	}
	return o
}

// peaks finds up to 10 strong lines whose normal is within spread degrees
// of center (90: horizontal lines, 0: vertical lines).
func peaks(e *edgeMap, center, spread int) []line {
	diag := int(math.Hypot(float64(e.w), float64(e.h))) + 1
	nt := 2*spread + 1
	acc := make([]float64, nt*(2*diag+1))
	pick := e.vert
	if center == 90 {
		pick = e.horiz
	}
	cs, sn := make([]float64, nt), make([]float64, nt)
	for k := 0; k < nt; k++ {
		a := float64(center-spread+k) * math.Pi / 180
		cs[k], sn[k] = math.Cos(a), math.Sin(a)
	}
	for y := 0; y < e.h; y++ {
		for x := 0; x < e.w; x++ {
			if !pick[y*e.w+x] {
				continue
			}
			for k := 0; k < nt; k++ {
				r := int(math.Round(float64(x)*cs[k]+float64(y)*sn[k])) + diag
				acc[k*(2*diag+1)+r]++
			}
		}
	}
	var out []line
	minVotes := float64(min(e.w, e.h)) * 0.15
	for len(out) < 10 {
		bi, bv := -1, minVotes
		for i, v := range acc {
			if v > bv {
				bi, bv = i, v
			}
		}
		if bi < 0 {
			break
		}
		k, r := bi/(2*diag+1), bi%(2*diag+1)
		out = append(out, line{rho: float64(r - diag), t: float64(center-spread+k) * math.Pi / 180})
		// suppress the neighbourhood: the same edge at a nearby angle
		for dk := -6; dk <= 6; dk++ {
			for dr := -8; dr <= 8; dr++ {
				kk, rr := k+dk, r+dr
				if kk >= 0 && kk < nt && rr >= 0 && rr <= 2*diag {
					acc[kk*(2*diag+1)+rr] = 0
				}
			}
		}
	}
	return out
}

// corners intersects the four lines; false when a corner lies well outside
// the photo.
func corners(top, bot, left, right line, w, h int) ([4]pt, bool) {
	var q [4]pt
	pairs := [4][2]line{{top, left}, {top, right}, {bot, right}, {bot, left}}
	m := 0.05 * float64(max(w, h))
	for i, p := range pairs {
		a, b := p[0], p[1]
		d := math.Cos(a.t)*math.Sin(b.t) - math.Sin(a.t)*math.Cos(b.t)
		if math.Abs(d) < 1e-6 {
			return q, false
		}
		x := (a.rho*math.Sin(b.t) - b.rho*math.Sin(a.t)) / d
		y := (b.rho*math.Cos(a.t) - a.rho*math.Cos(b.t)) / d
		if x < -m || y < -m || x > float64(w)+m || y > float64(h)+m {
			return q, false
		}
		q[i] = pt{math.Min(math.Max(x, 0), float64(w-1)), math.Min(math.Max(y, 0), float64(h-1))}
	}
	return q, true
}

// support: the share of points along a side that lie on an edge of the
// right direction (within 2 pixels).
func support(e *edgeMap, a, b pt, vertical bool) float64 {
	l := math.Hypot(b.x-a.x, b.y-a.y)
	n := int(l / 2)
	if n < 10 {
		return 0
	}
	pick := e.horiz
	if vertical {
		pick = e.vert
	}
	hits := 0
	for i := 0; i < n; i++ {
		f := (float64(i) + 0.5) / float64(n)
		x, y := a.x+(b.x-a.x)*f, a.y+(b.y-a.y)*f
		found := false
		for d := -2; d <= 2 && !found; d++ {
			xx, yy := int(math.Round(x)), int(math.Round(y))
			if vertical {
				xx += d
			} else {
				yy += d
			}
			if xx >= 0 && yy >= 0 && xx < e.w && yy < e.h && pick[yy*e.w+xx] {
				found = true
			}
		}
		if found {
			hits++
		}
	}
	return float64(hits) / float64(n)
}

// sane: a cover photographed at an angle still has corners near 90°.
func sane(q [4]pt) bool {
	for i := 0; i < 4; i++ {
		a, b, c := q[(i+3)%4], q[i], q[(i+1)%4]
		v1 := pt{a.x - b.x, a.y - b.y}
		v2 := pt{c.x - b.x, c.y - b.y}
		l := math.Hypot(v1.x, v1.y) * math.Hypot(v2.x, v2.y)
		if l == 0 {
			return false
		}
		ang := math.Acos(math.Max(-1, math.Min(1, (v1.x*v2.x+v1.y*v2.y)/l))) * 180 / math.Pi
		if ang < 55 || ang > 125 {
			return false
		}
	}
	return true
}

// warp maps the quadrilateral to an upright rectangle (perspective
// transform, bilinear sampling); the long side is at most max.
func warp(src *image.RGBA, q [4]pt, maxSide int) image.Image {
	dist := func(a, b pt) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }
	w := math.Max(dist(q[0], q[1]), dist(q[3], q[2]))
	h := math.Max(dist(q[0], q[3]), dist(q[1], q[2]))
	if s := float64(maxSide) / math.Max(w, h); s < 1 {
		w, h = w*s, h*s
	}
	W, H := max(1, int(math.Round(w))), max(1, int(math.Round(h)))
	m := homography([4]pt{{0, 0}, {float64(W), 0}, {float64(W), float64(H)}, {0, float64(H)}}, q)
	dst := image.NewRGBA(image.Rect(0, 0, W, H))
	b := src.Bounds()
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			u, v := float64(x)+0.5, float64(y)+0.5
			d := m[6]*u + m[7]*v + 1
			sx := (m[0]*u+m[1]*v+m[2])/d - 0.5
			sy := (m[3]*u+m[4]*v+m[5])/d - 0.5
			dst.SetRGBA(x, y, bilinear(src, b, sx, sy))
		}
	}
	return dst
}

func bilinear(img *image.RGBA, b image.Rectangle, x, y float64) color.RGBA {
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-float64(x0), y-float64(y0)
	at := func(x, y int) [4]float64 {
		x = min(max(x, b.Min.X), b.Max.X-1)
		y = min(max(y, b.Min.Y), b.Max.Y-1)
		o := img.PixOffset(x, y)
		p := img.Pix[o : o+4]
		return [4]float64{float64(p[0]), float64(p[1]), float64(p[2]), float64(p[3])}
	}
	a, c, d, e := at(x0, y0), at(x0+1, y0), at(x0, y0+1), at(x0+1, y0+1)
	var o [4]uint8
	for i := range o {
		v := a[i]*(1-fx)*(1-fy) + c[i]*fx*(1-fy) + d[i]*(1-fx)*fy + e[i]*fx*fy
		o[i] = uint8(math.Max(0, math.Min(255, math.Round(v))))
	}
	return color.RGBA{o[0], o[1], o[2], o[3]}
}

// homography solves the projective map taking from[i] to to[i]
// (h00..h21, h22 = 1).
func homography(from, to [4]pt) [8]float64 {
	var a [8][9]float64
	for i := 0; i < 4; i++ {
		x, y, X, Y := from[i].x, from[i].y, to[i].x, to[i].y
		a[2*i] = [9]float64{x, y, 1, 0, 0, 0, -x * X, -y * X, X}
		a[2*i+1] = [9]float64{0, 0, 0, x, y, 1, -x * Y, -y * Y, Y}
	}
	for c := 0; c < 8; c++ {
		p := c
		for r := c + 1; r < 8; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		a[c], a[p] = a[p], a[c]
		if a[c][c] == 0 {
			continue
		}
		for r := 0; r < 8; r++ {
			if r == c {
				continue
			}
			f := a[r][c] / a[c][c]
			for k := c; k < 9; k++ {
				a[r][k] -= f * a[c][k]
			}
		}
	}
	var h [8]float64
	for i := range h {
		if a[i][i] != 0 {
			h[i] = a[i][8] / a[i][i]
		}
	}
	return h
}

func polyArea(p []pt) float64 {
	var a float64
	for i := range p {
		j := (i + 1) % len(p)
		a += p[i].x*p[j].y - p[j].x*p[i].y
	}
	return math.Abs(a) / 2
}
