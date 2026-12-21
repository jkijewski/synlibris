package ocr

import (
	"math"
	"sort"
)

// dbBoxes turns the DB probability map into rotated line boxes, like
// PaddleOCR's DBPostProcess: threshold, connected regions, minimum-area
// rectangle, mean-score filter, then "unclip" (grow by area·ratio/perimeter).
func dbBoxes(prob []float32, w, h int, thresh, boxThresh float32, unclip float64) []rbox {
	label := make([]int32, w*h)
	var boxes []rbox
	var stack []int
	next := int32(0)
	for start := 0; start < w*h; start++ {
		if prob[start] <= thresh || label[start] != 0 {
			continue
		}
		next++
		label[start] = next
		stack = append(stack[:0], start)
		var pts [][2]float64
		var sum float64
		var n int
		for len(stack) > 0 {
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := p%w, p/w
			sum += float64(prob[p])
			n++
			edge := false
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					xx, yy := x+dx, y+dy
					if xx < 0 || yy < 0 || xx >= w || yy >= h {
						edge = true
						continue
					}
					q := yy*w + xx
					if prob[q] <= thresh {
						edge = true
						continue
					}
					if label[q] == 0 {
						label[q] = next
						stack = append(stack, q)
					}
				}
			}
			if edge {
				pts = append(pts, [2]float64{float64(x), float64(y)})
			}
		}
		if n < 10 || len(pts) < 3 {
			continue
		}
		if float32(sum/float64(n)) < boxThresh {
			continue
		}
		b, ok := minAreaRect(convexHull(pts))
		if !ok || math.Min(b.w, b.h) < 3 {
			continue
		}
		// grow: d = area·ratio / perimeter
		d := b.w * b.h * unclip / (2 * (b.w + b.h))
		b.w += 2 * d
		b.h += 2 * d
		if math.Min(b.w, b.h) < 5 {
			continue
		}
		boxes = append(boxes, b)
		if len(boxes) >= 1000 {
			break
		}
	}
	return boxes
}

// convexHull (Andrew's monotone chain).
func convexHull(p [][2]float64) [][2]float64 {
	sort.Slice(p, func(i, j int) bool {
		if p[i][0] != p[j][0] {
			return p[i][0] < p[j][0]
		}
		return p[i][1] < p[j][1]
	})
	cross := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	var h [][2]float64
	for _, q := range p {
		for len(h) >= 2 && cross(h[len(h)-2], h[len(h)-1], q) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	lower := len(h) + 1
	for i := len(p) - 2; i >= 0; i-- {
		q := p[i]
		for len(h) >= lower && cross(h[len(h)-2], h[len(h)-1], q) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	return h[:len(h)-1]
}

// minAreaRect by checking each hull edge direction. The result's w is the
// longer side, with u pointing right (text is read left to right).
func minAreaRect(h [][2]float64) (rbox, bool) {
	if len(h) < 3 {
		return rbox{}, false
	}
	best := math.Inf(1)
	var out rbox
	for i := range h {
		a, b := h[i], h[(i+1)%len(h)]
		ex, ey := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(ex, ey)
		if l == 0 {
			continue
		}
		ux, uy := ex/l, ey/l
		vx, vy := -uy, ux
		minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range h {
			pu := p[0]*ux + p[1]*uy
			pv := p[0]*vx + p[1]*vy
			minU, maxU = math.Min(minU, pu), math.Max(maxU, pu)
			minV, maxV = math.Min(minV, pv), math.Max(maxV, pv)
		}
		// pixel centres span one pixel less than the region
		wu, hv := maxU-minU+1, maxV-minV+1
		if area := wu * hv; area < best {
			best = area
			cu, cv := (minU+maxU)/2, (minV+maxV)/2
			out = rbox{cx: cu*ux + cv*vx, cy: cu*uy + cv*vy, w: wu, h: hv, a: math.Atan2(uy, ux)}
		}
	}
	if math.IsInf(best, 1) {
		return rbox{}, false
	}
	// make w the long side and the reading direction point right
	if out.h > out.w {
		out.w, out.h = out.h, out.w
		out.a += math.Pi / 2
	}
	for out.a > math.Pi/2 {
		out.a -= math.Pi
	}
	for out.a <= -math.Pi/2 {
		out.a += math.Pi
	}
	return out, true
}
