package importer

import "testing"

// An uploaded CSV file is outside data: no file may panic the parser.
func FuzzParseCSV(f *testing.F) {
	f.Add([]byte("Tytuł;Autor;ISBN\nLalka;Bolesław Prus;9788373271890\n"))
	f.Add([]byte("title,author,isbn\n\"a, b\",c,\"9780261103573\"\n"))
	f.Add([]byte("\xef\xbb\xbftitle\tisbn\r\nx\t1\r\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		tab, err := ParseCSV(b)
		if err != nil || tab == nil {
			return
		}
		format, m := DetectMapping(tab, "file.csv")
		Build(tab, m, format)
	})
}

// An uploaded XLSX file is outside data too.
func FuzzParseXLSX(f *testing.F) {
	f.Add([]byte("PK\x03\x04"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		tab, err := ParseXLSX(b)
		if err != nil || tab == nil {
			return
		}
		format, m := DetectMapping(tab, "file.xlsx")
		Build(tab, m, format)
	})
}
