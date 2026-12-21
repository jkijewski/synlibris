package ocr

import (
	"fmt"
	"runtime"
	"sync"

	"gonum.org/v1/gonum/blas"
	"gonum.org/v1/gonum/blas/gonum"
)

// Tensor is a dense row-major tensor of float32, or of int64 for shapes.
type Tensor struct {
	Shape []int
	F     []float32
	I     []int64
	Int   bool
	spare bool // Run marks an input whose buffer nothing reads afterwards
}

// buf returns a float buffer of n values: x's own when it is spare.
func buf(x *Tensor, n int) []float32 {
	if x != nil && x.spare && !x.Int && len(x.F) == n {
		return x.F
	}
	return make([]float32, n)
}

func (t *Tensor) Size() int {
	n := 1
	for _, d := range t.Shape {
		n *= d
	}
	return n
}

func newF(shape ...int) *Tensor {
	t := &Tensor{Shape: append([]int(nil), shape...)}
	t.F = make([]float32, t.Size())
	return t
}

func strides(shape []int) []int {
	s := make([]int, len(shape))
	acc := 1
	for i := len(shape) - 1; i >= 0; i-- {
		s[i] = acc
		acc *= shape[i]
	}
	return s
}

func (t *Tensor) String() string { return fmt.Sprintf("tensor%v int=%v", t.Shape, t.Int) }

// parallel runs f(lo, hi) over [0, n) split across the CPUs.
func parallel(n int, f func(lo, hi int)) {
	w := min(runtime.GOMAXPROCS(0), n)
	if w <= 1 || n < 2 {
		f(0, n)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + w - 1) / w
	for lo := 0; lo < n; lo += chunk {
		hi := min(lo+chunk, n)
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			f(lo, hi)
		}(lo, hi)
	}
	wg.Wait()
}

// broadcastShape returns the numpy broadcast of two shapes.
func broadcastShape(a, b []int) ([]int, error) {
	n := max(len(a), len(b))
	out := make([]int, n)
	for i := range n {
		da, db := 1, 1
		if j := len(a) - n + i; j >= 0 {
			da = a[j]
		}
		if j := len(b) - n + i; j >= 0 {
			db = b[j]
		}
		switch {
		case da == db:
			out[i] = da
		case da == 1:
			out[i] = db
		case db == 1:
			out[i] = da
		default:
			return nil, fmt.Errorf("cannot broadcast %v and %v", a, b)
		}
	}
	return out, nil
}

// bstrides gives strides of shape s viewed as out-shape (0 where broadcast).
func bstrides(s, out []int) []int {
	st := strides(s)
	r := make([]int, len(out))
	for i := range out {
		j := len(s) - len(out) + i
		if j >= 0 && s[j] != 1 {
			r[i] = st[j]
		}
	}
	return r
}

func sameShape(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// binary applies op elementwise with broadcasting.
func binaryOp(a, b *Tensor, f func(x, y float32) float32, fi func(x, y int64) int64) (*Tensor, error) {
	shape, err := broadcastShape(a.Shape, b.Shape)
	if err != nil {
		return nil, err
	}
	if a.Int && b.Int {
		out := &Tensor{Shape: shape, Int: true}
		out.I = make([]int64, out.Size())
		sa, sb := bstrides(a.Shape, shape), bstrides(b.Shape, shape)
		idx := make([]int, len(shape))
		for k := range out.I {
			ia, ib := 0, 0
			for d := range idx {
				ia += idx[d] * sa[d]
				ib += idx[d] * sb[d]
			}
			out.I[k] = fi(a.I[ia], b.I[ib])
			for d := len(idx) - 1; d >= 0; d-- {
				idx[d]++
				if idx[d] < shape[d] {
					break
				}
				idx[d] = 0
			}
		}
		return out, nil
	}
	a, b = toFloat(a), toFloat(b)
	out := &Tensor{Shape: shape}
	n := out.Size()
	if sameShape(a.Shape, shape) {
		out.F = buf(a, n)
	} else {
		out.F = make([]float32, n)
	}
	switch {
	case sameShape(a.Shape, b.Shape):
		parallel(n, func(lo, hi int) {
			x, y, o := a.F[lo:hi], b.F[lo:hi], out.F[lo:hi]
			for i := range o {
				o[i] = f(x[i], y[i])
			}
		})
		return out, nil
	case len(b.F) == 1:
		y := b.F[0]
		parallel(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				out.F[i] = f(a.F[i], y)
			}
		})
		return out, nil
	case len(a.F) == 1:
		x := a.F[0]
		parallel(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				out.F[i] = f(x, b.F[i])
			}
		})
		return out, nil
	}
	// general: iterate over the last dimension in a tight loop
	sa, sb := bstrides(a.Shape, shape), bstrides(b.Shape, shape)
	last := shape[len(shape)-1]
	la, lb := sa[len(sa)-1], sb[len(sb)-1]
	rows := n / last
	parallel(rows, func(lo, hi int) {
		idx := make([]int, len(shape)-1)
		for r := lo; r < hi; r++ {
			rem := r
			ia, ib := 0, 0
			for d := len(idx) - 1; d >= 0; d-- {
				idx[d] = rem % shape[d]
				rem /= shape[d]
				ia += idx[d] * sa[d]
				ib += idx[d] * sb[d]
			}
			o := out.F[r*last : (r+1)*last]
			for i := range o {
				o[i] = f(a.F[ia+i*la], b.F[ib+i*lb])
			}
		}
	})
	return out, nil
}

func toFloat(t *Tensor) *Tensor {
	if !t.Int {
		return t
	}
	o := &Tensor{Shape: t.Shape, F: make([]float32, len(t.I))}
	for i, v := range t.I {
		o.F[i] = float32(v)
	}
	return o
}

// sgemm computes C[m×n] = A[m×k] · B[k×n] (row-major), C overwritten.
// gonum's pure-Go BLAS (SIMD assembly on amd64, no cgo) does the work.
func sgemm(m, n, k int, a, b, c []float32) {
	if m == 0 || n == 0 {
		return
	}
	if k == 0 {
		clear(c[:m*n])
		return
	}
	blasImpl.Sgemm(blas.NoTrans, blas.NoTrans, m, n, k, 1, a[:m*k], k, b[:k*n], n, 0, c[:m*n], n)
}

// sgemmLD is sgemm writing C with row stride ldc (a column strip of a wider matrix).
func sgemmLD(m, n, k int, a, b, c []float32, ldc int) {
	if m == 0 || n == 0 || k == 0 {
		return
	}
	blasImpl.Sgemm(blas.NoTrans, blas.NoTrans, m, n, k, 1, a[:m*k], k, b[:k*n], n, 0, c[:(m-1)*ldc+n], ldc)
}

var blasImpl gonum.Implementation
