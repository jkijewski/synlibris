package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

// workbook makes an .xlsx whose sheet and shared strings are written by the callers.
func workbook(t *testing.T, sheet, shared func(io.Writer)) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, f := range map[string]func(io.Writer){"xl/worksheets/sheet1.xml": sheet, "xl/sharedStrings.xml": shared} {
		if f == nil {
			continue
		}
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f(w)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestImportFilesThatUnpackHuge(t *testing.T) { // NFR-060, IMP-020
	rows := func(n int, row string) func(io.Writer) {
		return func(w io.Writer) {
			fmt.Fprint(w, `<worksheet><sheetData><row><c t="str"><v>Title</v></c></row>`)
			chunk := strings.Repeat(row, 1000)
			for range n / 1000 {
				fmt.Fprint(w, chunk)
			}
			fmt.Fprint(w, `</sheetData></worksheet>`)
		}
	}
	for name, file := range map[string][]byte{
		"few cells far to the right": workbook(t, rows(50_000, `<row><c r="BXX1"><v>1</v></c></row>`), nil),
		"many empty cells":           workbook(t, rows(100_000, `<row>`+strings.Repeat(`<c/>`, 30)+`</row>`), nil),
		"long worksheet": workbook(t, func(w io.Writer) {
			fmt.Fprint(w, `<worksheet><sheetData>`)
			space := bytes.Repeat([]byte(" "), 1<<20)
			for range maxSheetBytes>>20 + 1 {
				_, _ = w.Write(space)
			}
			fmt.Fprint(w, `</sheetData></worksheet>`)
		}, nil),
		"long shared strings": workbook(t, rows(1000, `<row><c><v>1</v></c></row>`), func(w io.Writer) {
			_, _ = w.Write(bytes.Repeat([]byte(" "), MaxFileBytes+1))
		}),
	} {
		if _, err := ParseXLSX(file); !errors.Is(err, errTooManyCells) {
			t.Errorf("%s (%d bytes): %v", name, len(file), err)
		}
	}
	csv := "Title\n" + strings.Repeat(strings.Repeat(",", 1999)+"\n", MaxCells/2000+1)
	if _, err := ParseCSV([]byte(csv)); !errors.Is(err, errTooManyCells) {
		t.Errorf("CSV of commas: %v", err)
	}
}

func TestLargeSpreadsheetStillImports(t *testing.T) { // IMP-020
	row := `<row>` + strings.Repeat(`<c t="str"><v>some text</v></c>`, 36) + `</row>`
	file := workbook(t, func(w io.Writer) {
		fmt.Fprint(w, `<worksheet><sheetData><row><c t="str"><v>Title</v></c></row>`)
		for range 20_000 {
			fmt.Fprint(w, row)
		}
		fmt.Fprint(w, `</sheetData></worksheet>`)
	}, nil)
	tb, err := ParseXLSX(file)
	if err != nil || len(tb.Rows) != 20_000 {
		t.Fatalf("20,000 copies: %v", err)
	}
}
