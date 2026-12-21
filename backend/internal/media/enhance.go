package media

import (
	"image"
	"math"
	"sort"
)

// Enhance corrects a cover photo's colour cast and lighting in place, with
// cautious limits so a cover's own colours survive (ADD-155):
//   - white balance from the brightest near-neutral pixels (paper, white
//     print), corrected only part of the way, each channel's gain within
//     0.9–1.15;
//   - levels: the darkest and brightest 0.5 % stretched towards black and
//     white, gain at most 1.8;
//   - a dark photo brightened (gamma) so its median tone nears middle grey.
//
// It answers the mean change per channel value (0–255), so the caller can
// tell whether the result differs visibly from the photo.
func Enhance(img *image.RGBA) float64 {
	p := img.Pix
	n := len(p) / 4
	if n == 0 {
		return 0
	}
	gain := whiteGains(p, n)

	// Luminance after white balance, for levels and gamma.
	lum := make([]float64, n)
	for i := 0; i < n; i++ {
		r := math.Min(255, float64(p[4*i])*gain[0])
		g := math.Min(255, float64(p[4*i+1])*gain[1])
		b := math.Min(255, float64(p[4*i+2])*gain[2])
		lum[i] = 0.299*r + 0.587*g + 0.114*b
	}
	sorted := append([]float64(nil), lum...)
	sort.Float64s(sorted)
	pct := func(f float64) float64 { return sorted[min(n-1, int(f*float64(n)))] }
	lo, hi := math.Min(pct(0.005), 40), math.Max(pct(0.995), 180)
	scale := math.Min(255/math.Max(hi-lo, 1), 1.8)
	med := (pct(0.5) - lo) * scale / 255
	gamma := 1.0
	if med > 0.02 && med < 0.40 {
		gamma = math.Max(0.65, math.Log(0.42)/math.Log(med))
	}

	// The tone curve works on luminance and scales the three channels alike,
	// so stretching the contrast does not strengthen a remaining cast.
	var curve [256]float64
	for v := range curve {
		x := math.Max(0, math.Min(1, (float64(v)-lo)*scale/255))
		curve[v] = 255 * math.Pow(x, gamma)
	}
	var diff float64
	for i := 0; i < n; i++ {
		y := lum[i]
		f := 1.0
		if y > 0.5 {
			f = curve[min(255, int(y+0.5))] / y
		}
		for c := 0; c < 3; c++ {
			o := p[4*i+c]
			v := uint8(math.Round(math.Min(255, float64(o)*gain[c]*f)))
			diff += math.Abs(float64(v) - float64(o))
			p[4*i+c] = v
		}
	}
	return diff / float64(3*n)
}

// whiteGains finds the channel gains that make the brightest near-neutral
// pixels grey. Without enough such pixels it changes nothing.
func whiteGains(p []uint8, n int) [3]float64 {
	type px struct{ r, g, b, y float64 }
	var cand []px
	for i := 0; i < n; i++ {
		r, g, b := float64(p[4*i]), float64(p[4*i+1]), float64(p[4*i+2])
		mx := math.Max(r, math.Max(g, b))
		mn := math.Min(r, math.Min(g, b))
		if mx < 70 || mx >= 254 || (mx-mn)/mx > 0.4 {
			continue
		}
		cand = append(cand, px{r, g, b, 0.299*r + 0.587*g + 0.114*b})
	}
	sort.Slice(cand, func(i, j int) bool { return cand[i].y > cand[j].y })
	k := min(len(cand), max(n/50, 1)) // the brightest 2 % of the photo
	if k < n/200 || k == 0 {
		return [3]float64{1, 1, 1}
	}
	var s [3]float64
	for _, c := range cand[:k] {
		s[0] += c.r
		s[1] += c.g
		s[2] += c.b
	}
	grey := (s[0] + s[1] + s[2]) / 3
	var g [3]float64
	for c := range g {
		// Only part of the way (power 0.6): the "white" of an old cover is
		// often cream or tinted on purpose.
		g[c] = math.Max(0.9, math.Min(1.15, math.Pow(grey/math.Max(s[c], 1), 0.6)))
	}
	return g
}
