package ocr

import (
	"fmt"
	"maps"
	"math"
)

// Model is a loaded ONNX graph run by a small pure-Go interpreter: only the
// operators the PP-OCR detection and recognition models use. Pure Go keeps
// the NAS package free of native libraries and of any vendor telemetry.
type Model struct {
	g        *pbGraph
	lastUse  map[string]int
	keepName map[string]bool
}

// LoadModel parses an ONNX file's bytes.
func LoadModel(b []byte) (*Model, error) {
	g, err := parseModel(b)
	if err != nil {
		return nil, err
	}
	m := &Model{g: g, lastUse: map[string]int{}, keepName: map[string]bool{}}
	for i, n := range g.Nodes {
		if _, ok := ops[n.Op]; !ok {
			return nil, fmt.Errorf("onnx: operator %s is not supported", n.Op)
		}
		for _, in := range n.Inputs {
			m.lastUse[in] = i
		}
	}
	for _, o := range g.Outputs {
		m.keepName[o] = true
	}
	return m, nil
}

// Run feeds one input and returns the first output.
func (m *Model) Run(input *Tensor) (*Tensor, error) {
	vals := map[string]*Tensor{}
	maps.Copy(vals, m.g.Inits)
	for _, in := range m.g.Inputs {
		if _, ok := vals[in]; !ok {
			vals[in] = input
			break
		}
	}
	for i, n := range m.g.Nodes {
		args := make([]*Tensor, len(n.Inputs))
		for j, name := range n.Inputs {
			if name == "" {
				continue
			}
			t, ok := vals[name]
			if !ok {
				return nil, fmt.Errorf("onnx: %s needs %s", n.Op, name)
			}
			args[j] = t
		}
		// the first input's buffer may be overwritten when this is its last
		// use and no other live name shares it (Identity, Reshape alias)
		if len(args) > 0 && args[0] != nil && !args[0].Int && len(args[0].F) > 0 && m.lastUse[n.Inputs[0]] == i && !m.keepName[n.Inputs[0]] {
			name := n.Inputs[0]
			_, isInit := m.g.Inits[name]
			shared := isInit || args[0] == input
			for j, other := range n.Inputs {
				if j > 0 && other == name {
					shared = true
				}
			}
			for k, v := range vals {
				if !shared && k != name && len(v.F) > 0 && &v.F[0] == &args[0].F[0] {
					shared = true
				}
			}
			if !shared {
				c := *args[0]
				c.spare = true
				args[0] = &c
			}
		}
		out, err := ops[n.Op](n, args)
		if err != nil {
			return nil, fmt.Errorf("onnx: %s: %w", n.Op, err)
		}
		if out.spare { // an op that passed its input through
			c := *out
			c.spare = false
			out = &c
		}
		vals[n.Outputs[0]] = out
		// free intermediates after their last use (initializers stay)
		for _, name := range n.Inputs {
			if m.lastUse[name] == i && !m.keepName[name] {
				if _, isInit := m.g.Inits[name]; !isInit {
					delete(vals, name)
				}
			}
		}
	}
	out, ok := vals[m.g.Outputs[0]]
	if !ok {
		return nil, fmt.Errorf("onnx: no output")
	}
	return out, nil
}

type opFunc func(n *pbNode, in []*Tensor) (*Tensor, error)

var ops map[string]opFunc

func init() {
	ops = map[string]opFunc{
		"Identity": func(_ *pbNode, in []*Tensor) (*Tensor, error) { return in[0], nil },
		"Constant": func(n *pbNode, _ []*Tensor) (*Tensor, error) {
			if a := n.Attrs["value"]; a != nil && a.T != nil {
				return a.T, nil
			}
			return nil, fmt.Errorf("no value")
		},
		"Add": func(_ *pbNode, in []*Tensor) (*Tensor, error) {
			return binaryOp(in[0], in[1], func(x, y float32) float32 { return x + y }, func(x, y int64) int64 { return x + y })
		},
		"Sub": func(_ *pbNode, in []*Tensor) (*Tensor, error) {
			return binaryOp(in[0], in[1], func(x, y float32) float32 { return x - y }, func(x, y int64) int64 { return x - y })
		},
		"Mul": func(_ *pbNode, in []*Tensor) (*Tensor, error) {
			return binaryOp(in[0], in[1], func(x, y float32) float32 { return x * y }, func(x, y int64) int64 { return x * y })
		},
		"Div": func(_ *pbNode, in []*Tensor) (*Tensor, error) {
			return binaryOp(in[0], in[1], func(x, y float32) float32 { return x / y }, func(x, y int64) int64 { return x / y })
		},
		"Pow": func(_ *pbNode, in []*Tensor) (*Tensor, error) {
			return binaryOp(in[0], in[1], func(x, y float32) float32 {
				if y == 2 {
					return x * x
				}
				return float32(math.Pow(float64(x), float64(y)))
			}, nil)
		},
		"Sqrt":               unary(func(x float32) float32 { return float32(math.Sqrt(float64(x))) }),
		"Relu":               unary(func(x float32) float32 { return max(x, 0) }),
		"Sigmoid":            unary(func(x float32) float32 { return float32(1 / (1 + math.Exp(-float64(x)))) }),
		"HardSigmoid":        hardSigmoid,
		"Conv":               conv,
		"ConvTranspose":      convTranspose,
		"BatchNormalization": batchNorm,
		"GlobalAveragePool":  globalAvgPool,
		"AveragePool":        avgPool,
		"Resize":             resize,
		"Concat":             concat,
		"Reshape":            reshape,
		"Shape": func(_ *pbNode, in []*Tensor) (*Tensor, error) {
			t := &Tensor{Shape: []int{len(in[0].Shape)}, Int: true}
			for _, d := range in[0].Shape {
				t.I = append(t.I, int64(d))
			}
			return t, nil
		},
		"Slice":      slice,
		"Squeeze":    squeeze,
		"Unsqueeze":  unsqueeze,
		"Transpose":  transpose,
		"MatMul":     matmul,
		"ReduceMean": reduceMean,
		"Softmax":    softmax,
	}
}

func unary(f func(float32) float32) opFunc {
	return func(_ *pbNode, in []*Tensor) (*Tensor, error) {
		x := toFloat(in[0])
		out := &Tensor{Shape: x.Shape, F: buf(in[0], len(x.F))}
		parallel(len(x.F), func(lo, hi int) {
			for i := lo; i < hi; i++ {
				out.F[i] = f(x.F[i])
			}
		})
		return out, nil
	}
}

func attrF(n *pbNode, k string, def float32) float32 {
	if a := n.Attrs[k]; a != nil {
		return a.F
	}
	return def
}

func attrI(n *pbNode, k string, def int64) int64 {
	if a := n.Attrs[k]; a != nil {
		return a.I
	}
	return def
}

func attrInts(n *pbNode, k string) []int {
	a := n.Attrs[k]
	if a == nil {
		return nil
	}
	out := make([]int, len(a.Ints))
	for i, v := range a.Ints {
		out[i] = int(v)
	}
	return out
}

func hardSigmoid(n *pbNode, in []*Tensor) (*Tensor, error) {
	alpha, beta := attrF(n, "alpha", 0.2), attrF(n, "beta", 0.5)
	return unary(func(x float32) float32 { return min(max(alpha*x+beta, 0), 1) })(n, in)
}

// conv supports NCHW 2-D convolution with groups (1, depthwise, or general).
func conv(n *pbNode, in []*Tensor) (*Tensor, error) {
	x, w := in[0], in[1]
	var bias []float32
	if len(in) > 2 && in[2] != nil {
		bias = in[2].F
	}
	if len(x.Shape) != 4 || len(w.Shape) != 4 {
		return nil, fmt.Errorf("conv needs 4-D, got %v %v", x.Shape, w.Shape)
	}
	N, C, H, W := x.Shape[0], x.Shape[1], x.Shape[2], x.Shape[3]
	M, cg, kh, kw := w.Shape[0], w.Shape[1], w.Shape[2], w.Shape[3]
	group := int(attrI(n, "group", 1))
	st := attrInts(n, "strides")
	if st == nil {
		st = []int{1, 1}
	}
	pads := attrInts(n, "pads")
	if pads == nil {
		pads = []int{0, 0, 0, 0}
	}
	dil := attrInts(n, "dilations")
	if dil == nil {
		dil = []int{1, 1}
	}
	if cg*group != C {
		return nil, fmt.Errorf("conv channels %d != %d×%d", C, cg, group)
	}
	OH := (H+pads[0]+pads[2]-dil[0]*(kh-1)-1)/st[0] + 1
	OW := (W+pads[1]+pads[3]-dil[1]*(kw-1)-1)/st[1] + 1
	out := newF(N, M, OH, OW)
	mg := M / group
	for b := range N {
		xb := x.F[b*C*H*W : (b+1)*C*H*W]
		ob := out.F[b*M*OH*OW : (b+1)*M*OH*OW]
		switch {
		case group == C && mg == 1: // depthwise
			parallel(C, func(lo, hi int) {
				for c := lo; c < hi; c++ {
					xc := xb[c*H*W : (c+1)*H*W]
					oc := ob[c*OH*OW : (c+1)*OH*OW]
					wc := w.F[c*kh*kw : (c+1)*kh*kw]
					var bv float32
					if bias != nil {
						bv = bias[c]
					}
					sy, sx, dy, dx := st[0], st[1], dil[0], dil[1]
					for oy := range OH {
						iy0 := oy*sy - pads[0]
						ky0, ky1 := 0, kh
						for ky0 < kh && iy0+ky0*dy < 0 {
							ky0++
						}
						for ky1 > ky0 && iy0+(ky1-1)*dy >= H {
							ky1--
						}
						orow := oc[oy*OW : (oy+1)*OW]
						for ox := range orow {
							ix0 := ox*sx - pads[1]
							kx0, kx1 := 0, kw
							for kx0 < kw && ix0+kx0*dx < 0 {
								kx0++
							}
							for kx1 > kx0 && ix0+(kx1-1)*dx >= W {
								kx1--
							}
							s := bv
							for ky := ky0; ky < ky1; ky++ {
								base := (iy0+ky*dy)*W + ix0
								wr := wc[ky*kw:]
								for kx := kx0; kx < kx1; kx++ {
									s += xc[base+kx*dx] * wr[kx]
								}
							}
							orow[ox] = s
						}
					}
				}
			})
		case kh == 1 && kw == 1 && st[0] == 1 && st[1] == 1 && pads[0] == 0 && pads[1] == 0 && group == 1:
			sgemm(M, H*W, C, w.F, xb, ob)
			addBias(ob, bias, M, OH*OW)
		default:
			// im2col per group in strips of output rows, then GEMM: the
			// column buffer stays under ~16 MB however large the photo
			K := cg * kh * kw
			strip := max(1, min(OH, colBudget/max(1, K*OW)))
			col := make([]float32, K*strip*OW)
			for g := range group {
				xg := xb[g*cg*H*W:]
				for oy0 := 0; oy0 < OH; oy0 += strip {
					oy1 := min(OH, oy0+strip)
					SW := (oy1 - oy0) * OW
					parallel(cg, func(lo, hi int) {
						for c := lo; c < hi; c++ {
							for ky := range kh {
								for kx := range kw {
									r := col[((c*kh+ky)*kw+kx)*SW:]
									for oy := oy0; oy < oy1; oy++ {
										iy := oy*st[0] - pads[0] + ky*dil[0]
										rr := r[(oy-oy0)*OW : (oy-oy0+1)*OW]
										for ox := range rr {
											ix := ox*st[1] - pads[1] + kx*dil[1]
											var v float32
											if iy >= 0 && iy < H && ix >= 0 && ix < W {
												v = xg[(c*H+iy)*W+ix]
											}
											rr[ox] = v
										}
									}
								}
							}
						}
					})
					sgemmLD(mg, SW, K, w.F[g*mg*K:(g+1)*mg*K], col[:K*SW], ob[g*mg*OH*OW+oy0*OW:], OH*OW)
				}
			}
			addBias(ob, bias, M, OH*OW)
		}
	}
	return out, nil
}

// colBudget caps the im2col buffer (floats).
const colBudget = 4 << 20

func addBias(o, bias []float32, m, hw int) {
	if bias == nil {
		return
	}
	for c := range m {
		bv := bias[c]
		r := o[c*hw : (c+1)*hw]
		for i := range r {
			r[i] += bv
		}
	}
}

// convTranspose supports group 1, no padding (the 2×2 stride-2 upsampling).
func convTranspose(n *pbNode, in []*Tensor) (*Tensor, error) {
	x, w := in[0], in[1]
	N, C, H, W := x.Shape[0], x.Shape[1], x.Shape[2], x.Shape[3]
	M, kh, kw := w.Shape[1], w.Shape[2], w.Shape[3]
	st := attrInts(n, "strides")
	if st == nil {
		st = []int{1, 1}
	}
	if attrI(n, "group", 1) != 1 {
		return nil, fmt.Errorf("convtranspose group > 1")
	}
	if p := attrInts(n, "pads"); p != nil && (p[0] != 0 || p[1] != 0 || p[2] != 0 || p[3] != 0) {
		return nil, fmt.Errorf("convtranspose pads")
	}
	OH, OW := (H-1)*st[0]+kh, (W-1)*st[1]+kw
	out := newF(N, M, OH, OW)
	for b := range N {
		xb := x.F[b*C*H*W:]
		ob := out.F[b*M*OH*OW:]
		parallel(M, func(lo, hi int) {
			for m := lo; m < hi; m++ {
				om := ob[m*OH*OW : (m+1)*OH*OW]
				if len(in) > 2 && in[2] != nil {
					for i := range om {
						om[i] = in[2].F[m]
					}
				}
				for c := range C {
					xc := xb[c*H*W : (c+1)*H*W]
					wk := w.F[(c*M+m)*kh*kw : (c*M+m+1)*kh*kw]
					for y := range H {
						for xx := range W {
							v := xc[y*W+xx]
							for ky := range kh {
								row := om[(y*st[0]+ky)*OW+xx*st[1]:]
								for kx := range kw {
									row[kx] += v * wk[ky*kw+kx]
								}
							}
						}
					}
				}
			}
		})
	}
	return out, nil
}

func batchNorm(n *pbNode, in []*Tensor) (*Tensor, error) {
	x, sc, b, mean, vr := in[0], in[1], in[2], in[3], in[4]
	eps := attrF(n, "epsilon", 1e-5)
	C := x.Shape[1]
	hw := 1
	for _, d := range x.Shape[2:] {
		hw *= d
	}
	out := &Tensor{Shape: x.Shape, F: buf(x, len(x.F))}
	N := x.Shape[0]
	for bi := range N {
		for c := range C {
			k := sc.F[c] / float32(math.Sqrt(float64(vr.F[c]+eps)))
			o := b.F[c] - mean.F[c]*k
			base := (bi*C + c) * hw
			for i := base; i < base+hw; i++ {
				out.F[i] = x.F[i]*k + o
			}
		}
	}
	return out, nil
}

func globalAvgPool(_ *pbNode, in []*Tensor) (*Tensor, error) {
	x := in[0]
	N, C := x.Shape[0], x.Shape[1]
	hw := x.Size() / (N * C)
	out := newF(N, C, 1, 1)
	for i := 0; i < N*C; i++ {
		var s float32
		for _, v := range x.F[i*hw : (i+1)*hw] {
			s += v
		}
		out.F[i] = s / float32(hw)
	}
	return out, nil
}

func avgPool(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := in[0]
	k, st := attrInts(n, "kernel_shape"), attrInts(n, "strides")
	if p := attrInts(n, "pads"); p != nil && (p[0] != 0 || p[1] != 0 || p[2] != 0 || p[3] != 0) {
		return nil, fmt.Errorf("averagepool pads")
	}
	N, C, H, W := x.Shape[0], x.Shape[1], x.Shape[2], x.Shape[3]
	OH, OW := (H-k[0])/st[0]+1, (W-k[1])/st[1]+1
	out := newF(N, C, OH, OW)
	inv := 1 / float32(k[0]*k[1])
	for nc := 0; nc < N*C; nc++ {
		xc := x.F[nc*H*W:]
		oc := out.F[nc*OH*OW:]
		for oy := range OH {
			for ox := range OW {
				var s float32
				for ky := 0; ky < k[0]; ky++ {
					for kx := 0; kx < k[1]; kx++ {
						s += xc[(oy*st[0]+ky)*W+ox*st[1]+kx]
					}
				}
				oc[oy*OW+ox] = s * inv
			}
		}
	}
	return out, nil
}

// resize: nearest, asymmetric, floor (the only mode the models use).
func resize(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := in[0]
	if m := n.Attrs["mode"]; m != nil && m.S != "nearest" {
		return nil, fmt.Errorf("resize mode %s", m.S)
	}
	N, C, H, W := x.Shape[0], x.Shape[1], x.Shape[2], x.Shape[3]
	var OH, OW int
	if len(in) > 3 && in[3] != nil && in[3].Size() == 4 {
		s := in[3]
		OH, OW = int(s.I[2]), int(s.I[3])
	} else if len(in) > 2 && in[2] != nil && in[2].Size() == 4 {
		s := toFloat(in[2]).F
		OH, OW = int(math.Floor(float64(float32(H)*s[2]))), int(math.Floor(float64(float32(W)*s[3])))
	} else if len(in) > 1 && in[1] != nil && in[1].Size() == 4 { // opset 10: scales is input 1
		s := toFloat(in[1]).F
		OH, OW = int(float32(H)*s[2]), int(float32(W)*s[3])
	} else {
		return nil, fmt.Errorf("resize without scales or sizes")
	}
	sy, sx := float64(H)/float64(OH), float64(W)/float64(OW)
	out := newF(N, C, OH, OW)
	parallel(N*C, func(lo, hi int) {
		for nc := lo; nc < hi; nc++ {
			xc := x.F[nc*H*W:]
			oc := out.F[nc*OH*OW:]
			for oy := 0; oy < OH; oy++ {
				iy := min(int(math.Floor(float64(oy)*sy)), H-1)
				for ox := 0; ox < OW; ox++ {
					ix := min(int(math.Floor(float64(ox)*sx)), W-1)
					oc[oy*OW+ox] = xc[iy*W+ix]
				}
			}
		}
	})
	return out, nil
}

func normAxis(a, rank int) int {
	if a < 0 {
		a += rank
	}
	return a
}

func concat(n *pbNode, in []*Tensor) (*Tensor, error) {
	axis := normAxis(int(attrI(n, "axis", 0)), len(in[0].Shape))
	isInt := true
	for _, t := range in {
		isInt = isInt && t.Int
	}
	shape := append([]int(nil), in[0].Shape...)
	shape[axis] = 0
	for _, t := range in {
		shape[axis] += t.Shape[axis]
	}
	outer := 1
	for _, d := range shape[:axis] {
		outer *= d
	}
	inner := 1
	for _, d := range shape[axis+1:] {
		inner *= d
	}
	out := &Tensor{Shape: shape, Int: isInt}
	if isInt {
		out.I = make([]int64, 0, out.Size())
		for o := 0; o < outer; o++ {
			for _, t := range in {
				blk := t.Shape[axis] * inner
				out.I = append(out.I, t.I[o*blk:(o+1)*blk]...)
			}
		}
		return out, nil
	}
	out.F = make([]float32, 0, out.Size())
	for o := 0; o < outer; o++ {
		for _, t := range in {
			t = toFloat(t)
			blk := t.Shape[axis] * inner
			out.F = append(out.F, t.F[o*blk:(o+1)*blk]...)
		}
	}
	return out, nil
}

func reshape(_ *pbNode, in []*Tensor) (*Tensor, error) {
	x, s := in[0], in[1]
	shape := make([]int, len(s.I))
	known, neg := 1, -1
	for i, v := range s.I {
		switch {
		case v == 0:
			shape[i] = x.Shape[i]
		case v == -1:
			neg = i
			continue
		default:
			shape[i] = int(v)
		}
		known *= shape[i]
	}
	if neg >= 0 {
		shape[neg] = x.Size() / known
	}
	out := &Tensor{Shape: shape, F: x.F, I: x.I, Int: x.Int}
	if out.Size() != x.Size() {
		return nil, fmt.Errorf("reshape %v to %v", x.Shape, shape)
	}
	return out, nil
}

// slice (opset < 10): starts, ends and axes are attributes.
func slice(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := in[0]
	starts, ends, axes := attrInts(n, "starts"), attrInts(n, "ends"), attrInts(n, "axes")
	if axes == nil {
		for i := range starts {
			axes = append(axes, i)
		}
	}
	rank := len(x.Shape)
	lo, hi := make([]int, rank), append([]int(nil), x.Shape...)
	for i, a := range axes {
		a = normAxis(a, rank)
		d := x.Shape[a]
		s, e := starts[i], ends[i]
		if s < 0 {
			s += d
		}
		if e < 0 {
			e += d
		}
		lo[a], hi[a] = max(0, min(s, d)), max(0, min(e, d))
	}
	shape := make([]int, rank)
	for i := range shape {
		shape[i] = hi[i] - lo[i]
	}
	out := &Tensor{Shape: shape, Int: x.Int}
	n2 := out.Size()
	st := strides(x.Shape)
	idx := make([]int, rank)
	if x.Int {
		out.I = make([]int64, n2)
	} else {
		out.F = make([]float32, n2)
	}
	for k := range n2 {
		src := 0
		for d := range idx {
			src += (idx[d] + lo[d]) * st[d]
		}
		if x.Int {
			out.I[k] = x.I[src]
		} else {
			out.F[k] = x.F[src]
		}
		for d := rank - 1; d >= 0; d-- {
			idx[d]++
			if idx[d] < shape[d] {
				break
			}
			idx[d] = 0
		}
	}
	return out, nil
}

func squeeze(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := in[0]
	axes := attrInts(n, "axes")
	drop := map[int]bool{}
	for _, a := range axes {
		drop[normAxis(a, len(x.Shape))] = true
	}
	var shape []int
	for i, d := range x.Shape {
		if (axes == nil && d == 1) || drop[i] {
			continue
		}
		shape = append(shape, d)
	}
	return &Tensor{Shape: shape, F: x.F, I: x.I, Int: x.Int}, nil
}

func unsqueeze(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := in[0]
	axes := attrInts(n, "axes")
	rank := len(x.Shape) + len(axes)
	add := map[int]bool{}
	for _, a := range axes {
		add[normAxis(a, rank)] = true
	}
	shape := make([]int, 0, rank)
	j := 0
	for i := range rank {
		if add[i] {
			shape = append(shape, 1)
		} else {
			shape = append(shape, x.Shape[j])
			j++
		}
	}
	return &Tensor{Shape: shape, F: x.F, I: x.I, Int: x.Int}, nil
}

func transpose(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := toFloat(in[0])
	rank := len(x.Shape)
	perm := attrInts(n, "perm")
	if perm == nil {
		for i := rank - 1; i >= 0; i-- {
			perm = append(perm, i)
		}
	}
	shape := make([]int, rank)
	for i, p := range perm {
		shape[i] = x.Shape[p]
	}
	st := strides(x.Shape)
	pst := make([]int, rank)
	for i, p := range perm {
		pst[i] = st[p]
	}
	out := &Tensor{Shape: shape, F: make([]float32, len(x.F))}
	last := shape[rank-1]
	ls := pst[rank-1]
	rows := len(x.F) / max(last, 1)
	parallel(rows, func(lo, hi int) {
		idx := make([]int, rank-1)
		for r := lo; r < hi; r++ {
			rem, src := r, 0
			for d := rank - 2; d >= 0; d-- {
				idx[d] = rem % shape[d]
				rem /= shape[d]
				src += idx[d] * pst[d]
			}
			o := out.F[r*last : (r+1)*last]
			for i := range o {
				o[i] = x.F[src+i*ls]
			}
		}
	})
	return out, nil
}

// matmul: batched [..., M, K] × [..., K, N] with broadcast batch dims.
func matmul(_ *pbNode, in []*Tensor) (*Tensor, error) {
	a, b := toFloat(in[0]), toFloat(in[1])
	if len(a.Shape) < 2 || len(b.Shape) < 2 {
		return nil, fmt.Errorf("matmul 1-D not supported: %v %v", a.Shape, b.Shape)
	}
	M, K := a.Shape[len(a.Shape)-2], a.Shape[len(a.Shape)-1]
	K2, N := b.Shape[len(b.Shape)-2], b.Shape[len(b.Shape)-1]
	if K != K2 {
		return nil, fmt.Errorf("matmul %v × %v", a.Shape, b.Shape)
	}
	batch, err := broadcastShape(a.Shape[:len(a.Shape)-2], b.Shape[:len(b.Shape)-2])
	if err != nil {
		return nil, err
	}
	nb := 1
	for _, d := range batch {
		nb *= d
	}
	shape := append(append([]int(nil), batch...), M, N)
	out := newF(shape...)
	sa := bstrides(a.Shape[:len(a.Shape)-2], batch)
	sb := bstrides(b.Shape[:len(b.Shape)-2], batch)
	idx := make([]int, len(batch))
	for bi := 0; bi < nb; bi++ {
		rem, ia, ib := bi, 0, 0
		for d := len(batch) - 1; d >= 0; d-- {
			idx[d] = rem % batch[d]
			rem /= batch[d]
			ia += idx[d] * sa[d]
			ib += idx[d] * sb[d]
		}
		sgemm(M, N, K, a.F[ia*M*K:ia*M*K+M*K], b.F[ib*K*N:ib*K*N+K*N], out.F[bi*M*N:(bi+1)*M*N])
	}
	return out, nil
}

func reduceMean(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := toFloat(in[0])
	axes := attrInts(n, "axes")
	if len(axes) != 1 || normAxis(axes[0], len(x.Shape)) != len(x.Shape)-1 {
		return nil, fmt.Errorf("reducemean only over the last axis")
	}
	last := x.Shape[len(x.Shape)-1]
	rows := x.Size() / last
	shape := append([]int(nil), x.Shape...)
	if attrI(n, "keepdims", 1) == 1 {
		shape[len(shape)-1] = 1
	} else {
		shape = shape[:len(shape)-1]
	}
	out := &Tensor{Shape: shape, F: make([]float32, rows)}
	for r := range rows {
		var s float32
		for _, v := range x.F[r*last : (r+1)*last] {
			s += v
		}
		out.F[r] = s / float32(last)
	}
	return out, nil
}

// softmax with opset < 13 semantics: the input is flattened to 2-D at axis.
func softmax(n *pbNode, in []*Tensor) (*Tensor, error) {
	x := toFloat(in[0])
	axis := normAxis(int(attrI(n, "axis", 1)), len(x.Shape))
	inner := 1
	for _, d := range x.Shape[axis:] {
		inner *= d
	}
	rows := x.Size() / inner
	out := &Tensor{Shape: x.Shape, F: make([]float32, len(x.F))}
	parallel(rows, func(lo, hi int) {
		for r := lo; r < hi; r++ {
			row, o := x.F[r*inner:(r+1)*inner], out.F[r*inner:(r+1)*inner]
			mx := row[0]
			for _, v := range row {
				mx = max(mx, v)
			}
			var s float64
			for i, v := range row {
				e := math.Exp(float64(v - mx))
				o[i] = float32(e)
				s += e
			}
			for i := range o {
				o[i] = float32(float64(o[i]) / s)
			}
		}
	})
	return out, nil
}
