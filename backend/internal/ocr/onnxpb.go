package ocr

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// A minimal reader for the parts of the ONNX protobuf format the OCR models
// use (graph, nodes, attributes, tensors). No protobuf library is needed.

type pbReader struct {
	b []byte
	i int
}

func (r *pbReader) varint() (uint64, error) {
	v, n := binary.Uvarint(r.b[r.i:])
	if n <= 0 {
		return 0, errors.New("onnx: bad varint")
	}
	r.i += n
	return v, nil
}

// next returns the field number, wire type and, for length-delimited
// fields, the payload; for varint/fixed fields the value in v.
func (r *pbReader) next() (field int, wire int, v uint64, data []byte, err error) {
	key, err := r.varint()
	if err != nil {
		return
	}
	field, wire = int(key>>3), int(key&7)
	switch wire {
	case 0:
		v, err = r.varint()
	case 1:
		if r.i+8 > len(r.b) {
			return 0, 0, 0, nil, errors.New("onnx: short fixed64")
		}
		v = binary.LittleEndian.Uint64(r.b[r.i:])
		r.i += 8
	case 2:
		var l uint64
		l, err = r.varint()
		if err != nil {
			return
		}
		if r.i+int(l) > len(r.b) || int(l) < 0 {
			return 0, 0, 0, nil, errors.New("onnx: short field")
		}
		data = r.b[r.i : r.i+int(l)]
		r.i += int(l)
	case 5:
		if r.i+4 > len(r.b) {
			return 0, 0, 0, nil, errors.New("onnx: short fixed32")
		}
		v = uint64(binary.LittleEndian.Uint32(r.b[r.i:]))
		r.i += 4
	default:
		err = fmt.Errorf("onnx: wire type %d", wire)
	}
	return
}

func (r *pbReader) done() bool { return r.i >= len(r.b) }

type pbNode struct {
	Inputs, Outputs []string
	Op              string
	Attrs           map[string]*pbAttr
}

type pbAttr struct {
	F      float32
	I      int64
	S      string
	T      *Tensor
	Floats []float32
	Ints   []int64
}

type pbGraph struct {
	Nodes   []*pbNode
	Inits   map[string]*Tensor
	Inputs  []string
	Outputs []string
}

func parseModel(b []byte) (*pbGraph, error) {
	r := &pbReader{b: b}
	for !r.done() {
		f, _, _, data, err := r.next()
		if err != nil {
			return nil, err
		}
		if f == 7 {
			return parseGraph(data)
		}
	}
	return nil, errors.New("onnx: no graph")
}

func parseGraph(b []byte) (*pbGraph, error) {
	g := &pbGraph{Inits: map[string]*Tensor{}}
	r := &pbReader{b: b}
	for !r.done() {
		f, _, _, data, err := r.next()
		if err != nil {
			return nil, err
		}
		switch f {
		case 1:
			n, err := parseNode(data)
			if err != nil {
				return nil, err
			}
			g.Nodes = append(g.Nodes, n)
		case 5:
			name, t, err := parseTensor(data)
			if err != nil {
				return nil, err
			}
			g.Inits[name] = t
		case 11, 12:
			name, err := parseValueInfoName(data)
			if err != nil {
				return nil, err
			}
			if f == 11 {
				g.Inputs = append(g.Inputs, name)
			} else {
				g.Outputs = append(g.Outputs, name)
			}
		}
	}
	return g, nil
}

func parseValueInfoName(b []byte) (string, error) {
	r := &pbReader{b: b}
	for !r.done() {
		f, _, _, data, err := r.next()
		if err != nil {
			return "", err
		}
		if f == 1 {
			return string(data), nil
		}
	}
	return "", nil
}

func parseNode(b []byte) (*pbNode, error) {
	n := &pbNode{Attrs: map[string]*pbAttr{}}
	r := &pbReader{b: b}
	for !r.done() {
		f, _, _, data, err := r.next()
		if err != nil {
			return nil, err
		}
		switch f {
		case 1:
			n.Inputs = append(n.Inputs, string(data))
		case 2:
			n.Outputs = append(n.Outputs, string(data))
		case 4:
			n.Op = string(data)
		case 5:
			name, a, err := parseAttr(data)
			if err != nil {
				return nil, err
			}
			n.Attrs[name] = a
		}
	}
	return n, nil
}

func parseAttr(b []byte) (string, *pbAttr, error) {
	a := &pbAttr{}
	var name string
	r := &pbReader{b: b}
	for !r.done() {
		f, wire, v, data, err := r.next()
		if err != nil {
			return "", nil, err
		}
		switch f {
		case 1:
			name = string(data)
		case 2:
			a.F = math.Float32frombits(uint32(v))
		case 3:
			a.I = int64(v)
		case 4:
			a.S = string(data)
		case 5:
			_, t, err := parseTensor(data)
			if err != nil {
				return "", nil, err
			}
			a.T = t
		case 7:
			if wire == 2 {
				for i := 0; i+4 <= len(data); i += 4 {
					a.Floats = append(a.Floats, math.Float32frombits(binary.LittleEndian.Uint32(data[i:])))
				}
			} else {
				a.Floats = append(a.Floats, math.Float32frombits(uint32(v)))
			}
		case 8:
			if wire == 2 {
				ir := &pbReader{b: data}
				for !ir.done() {
					x, err := ir.varint()
					if err != nil {
						return "", nil, err
					}
					a.Ints = append(a.Ints, int64(x))
				}
			} else {
				a.Ints = append(a.Ints, int64(v))
			}
		}
	}
	return name, a, nil
}

const (
	dtFloat = 1
	dtInt32 = 6
	dtInt64 = 7
)

func parseTensor(b []byte) (string, *Tensor, error) {
	var dims []int
	var dtype int
	var name string
	var raw []byte
	var fl []float32
	var in []int64
	r := &pbReader{b: b}
	for !r.done() {
		f, wire, v, data, err := r.next()
		if err != nil {
			return "", nil, err
		}
		switch f {
		case 1:
			if wire == 2 {
				ir := &pbReader{b: data}
				for !ir.done() {
					x, err := ir.varint()
					if err != nil {
						return "", nil, err
					}
					dims = append(dims, int(int64(x)))
				}
			} else {
				dims = append(dims, int(int64(v)))
			}
		case 2:
			dtype = int(v)
		case 4:
			if wire == 2 {
				for i := 0; i+4 <= len(data); i += 4 {
					fl = append(fl, math.Float32frombits(binary.LittleEndian.Uint32(data[i:])))
				}
			} else {
				fl = append(fl, math.Float32frombits(uint32(v)))
			}
		case 5, 7:
			if wire == 2 {
				ir := &pbReader{b: data}
				for !ir.done() {
					x, err := ir.varint()
					if err != nil {
						return "", nil, err
					}
					in = append(in, int64(x))
				}
			} else {
				in = append(in, int64(v))
			}
		case 8:
			name = string(data)
		case 9:
			raw = data
		}
	}
	t := &Tensor{Shape: dims}
	n := t.Size()
	switch dtype {
	case dtFloat:
		if raw != nil {
			fl = make([]float32, len(raw)/4)
			for i := range fl {
				fl[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
			}
		}
		t.F = fl
		if len(t.F) != n {
			return "", nil, fmt.Errorf("onnx: tensor %s has %d values, shape %v", name, len(t.F), dims)
		}
	case dtInt64, dtInt32:
		if raw != nil {
			step := 8
			if dtype == dtInt32 {
				step = 4
			}
			in = make([]int64, len(raw)/step)
			for i := range in {
				if step == 8 {
					in[i] = int64(binary.LittleEndian.Uint64(raw[i*8:]))
				} else {
					in[i] = int64(int32(binary.LittleEndian.Uint32(raw[i*4:])))
				}
			}
		}
		t.I = in
		t.Int = true
		if len(t.I) != n {
			return "", nil, fmt.Errorf("onnx: int tensor %s has %d values, shape %v", name, len(t.I), dims)
		}
	default:
		return "", nil, fmt.Errorf("onnx: tensor %s has unsupported type %d", name, dtype)
	}
	return name, t, nil
}
