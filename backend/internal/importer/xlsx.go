package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// ParseXLSX reads the first worksheet of an Office Open XML workbook (IMP-010):
// My Library's XLSX export, SynLibris' own, or any spreadsheet saved as
// .xlsx. Our own few lines instead of a third-party library: shared and
// inline strings, numbers (an ISBN stored as a number keeps all its digits)
// and dates (cells with a date format become YYYY-MM-DD).
func ParseXLSX(b []byte) (*Table, error) {
	bad := func(msg string) (*Table, error) {
		return nil, platform.Invalid("bad_xlsx", "The file could not be read as XLSX: "+msg)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return bad("it is not a workbook (old .xls files are not supported; save as .xlsx or CSV)")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	read := func(name string) ([]byte, bool) {
		f := files[name]
		if f == nil || f.UncompressedSize64 > MaxFileBytes*4 {
			return nil, false
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, MaxFileBytes*4))
		return data, err == nil
	}
	sheet := firstSheet(read)
	data, ok := read(sheet)
	if !ok {
		return bad("no worksheet found")
	}
	var shared []string
	if s, ok := read("xl/sharedStrings.xml"); ok {
		shared = sharedStrings(s)
	}
	var dates map[int]bool
	if s, ok := read("xl/styles.xml"); ok {
		dates = dateStyles(s)
	}
	grid, err := sheetCells(data, shared, dates)
	if err != nil {
		return bad(err.Error())
	}
	if len(grid) == 0 {
		return nil, platform.Invalid("empty", "The file is empty.")
	}
	t := &Table{Header: grid[0]}
	for i := range t.Header {
		t.Header[i] = strings.TrimSpace(t.Header[i])
	}
	for _, row := range grid[1:] {
		for _, c := range row {
			if strings.TrimSpace(c) != "" {
				t.Rows = append(t.Rows, row)
				break
			}
		}
	}
	if len(t.Rows) == 0 {
		return nil, platform.Invalid("empty", "The file has a header but no rows.")
	}
	return t, nil
}

// firstSheet finds the first worksheet's part through the workbook and its
// relationships; xl/worksheets/sheet1.xml when they say nothing.
func firstSheet(read func(string) ([]byte, bool)) string {
	const fallback = "xl/worksheets/sheet1.xml"
	wb, ok := read("xl/workbook.xml")
	if !ok {
		return fallback
	}
	var w struct {
		Sheets []struct {
			RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if xml.Unmarshal(wb, &w) != nil || len(w.Sheets) == 0 {
		return fallback
	}
	rels, ok := read("xl/_rels/workbook.xml.rels")
	if !ok {
		return fallback
	}
	var r struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(rels, &r) != nil {
		return fallback
	}
	for _, x := range r.Rels {
		if x.ID == w.Sheets[0].RID {
			if strings.HasPrefix(x.Target, "/") {
				return strings.TrimPrefix(x.Target, "/")
			}
			return path.Clean("xl/" + x.Target)
		}
	}
	return fallback
}

// sharedStrings reads xl/sharedStrings.xml: plain <t> or rich-text runs.
func sharedStrings(data []byte) []string {
	var out []string
	d := xml.NewDecoder(bytes.NewReader(data))
	var cur strings.Builder
	in, inT := false, false
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "si":
				in = true
				cur.Reset()
			case "t":
				inT = in
			case "rPh": // phonetic hints are not part of the text
				_ = d.Skip()
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "si":
				out = append(out, cur.String())
				in = false
			case "t":
				inT = false
			}
		case xml.CharData:
			if inT {
				cur.Write(e)
			}
		}
	}
	return out
}

// dateStyles returns the cell style indexes whose number format is a date.
func dateStyles(data []byte) map[int]bool {
	var st struct {
		NumFmts []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Xfs []struct {
			NumFmt int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if xml.Unmarshal(data, &st) != nil {
		return nil
	}
	custom := map[int]bool{}
	for _, f := range st.NumFmts {
		code := strings.ToLower(f.Code)
		// drop quoted text and colours before looking for date letters
		var b strings.Builder
		quoted := false
		for _, r := range code {
			switch {
			case r == '"':
				quoted = !quoted
			case !quoted:
				b.WriteRune(r)
			}
		}
		c := b.String()
		if i := strings.Index(c, "]"); strings.HasPrefix(c, "[") && i > 0 {
			c = c[i+1:]
		}
		custom[f.ID] = strings.ContainsAny(c, "yd") || strings.Contains(c, "mmm")
	}
	out := map[int]bool{}
	for i, x := range st.Xfs {
		id := x.NumFmt
		if (id >= 14 && id <= 17) || id == 22 || (id >= 27 && id <= 36) || (id >= 50 && id <= 58) || custom[id] {
			out[i] = true
		}
	}
	return out
}

// sheetCells reads the rows of a worksheet into a grid of strings.
func sheetCells(data []byte, shared []string, dates map[int]bool) ([][]string, error) {
	type cell struct {
		Ref   string `xml:"r,attr"`
		Type  string `xml:"t,attr"`
		Style int    `xml:"s,attr"`
		V     string `xml:"v"`
		IS    struct {
			T string `xml:"t"`
			R []struct {
				T string `xml:"t"`
			} `xml:"r"`
		} `xml:"is"`
	}
	type row struct {
		N     int    `xml:"r,attr"`
		Cells []cell `xml:"c"`
	}
	var grid [][]string
	d := xml.NewDecoder(bytes.NewReader(data))
	next := 1
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "row" {
			continue
		}
		var r row
		if err := d.DecodeElement(&r, &se); err != nil {
			return nil, err
		}
		n := r.N
		if n < next {
			n = next
		}
		if n > 1_000_000 {
			break
		}
		for len(grid) < n-1 { // empty rows in between
			grid = append(grid, nil)
		}
		next = n + 1
		var out []string
		col := 0
		for _, c := range r.Cells {
			if c.Ref != "" {
				if i := colIndex(c.Ref); i >= 0 {
					col = i
				}
			}
			if col > 2000 {
				break
			}
			for len(out) < col {
				out = append(out, "")
			}
			var v string
			switch c.Type {
			case "s":
				if i, err := strconv.Atoi(strings.TrimSpace(c.V)); err == nil && i >= 0 && i < len(shared) {
					v = shared[i]
				}
			case "inlineStr":
				v = c.IS.T
				for _, x := range c.IS.R {
					v += x.T
				}
			case "b":
				v = map[string]string{"1": "TRUE", "0": "FALSE"}[c.V]
			case "str", "e":
				v = c.V
			default:
				v = number(c.V, dates[c.Style])
			}
			out = append(out, v)
			col++
		}
		grid = append(grid, out)
	}
	return grid, nil
}

// colIndex is the 0-based column of a cell reference such as "AB12".
func colIndex(ref string) int {
	n := 0
	seen := false
	for _, r := range ref {
		if r >= 'A' && r <= 'Z' {
			n = n*26 + int(r-'A'+1)
			seen = true
			continue
		}
		break
	}
	if !seen {
		return -1
	}
	return n - 1
}

// number writes a numeric cell as text: whole numbers without ".0" or an
// exponent (an ISBN typed as a number), dates as YYYY-MM-DD.
func number(v string, date bool) string {
	v = strings.TrimSpace(v)
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	if date && f > 0 && f < 2958466 {
		// Excel's day 0 is 1899-12-30 (the 1900 leap-year bug included)
		t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Add(time.Duration(math.Round(f*86400)) * time.Second)
		if t.Hour() == 0 && t.Minute() == 0 {
			return t.Format("2006-01-02")
		}
		return t.Format("2006-01-02 15:04")
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e16 {
		return strconv.FormatFloat(f, 'f', 0, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}
