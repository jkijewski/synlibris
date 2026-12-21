package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"testing"
)

func build(t *testing.T, name, csv string) (string, []Row) {
	t.Helper()
	tb, err := ParseCSV([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	format, m := DetectMapping(tb, name)
	return format, Build(tb, m, format)
}

// Lubimyczytać has no export of its own; its readers use community
// exporters that write Goodreads' columns with Polish shelves and 1–10
// ratings (lc-export.js, "Książkowy eksporter").
// spec: IMP-010
func TestLubimyczytac(t *testing.T) {
	format, rs := build(t, "lubimyczytac_export-2026-12-17.csv",
		"Title,Author,ISBN,My Rating,Average Rating,Publisher,Year Published,Original Publication Year,Date Read,Shelves,My Review\n"+
			"Lalka,Bolesław Prus,,9,\"7,8\",,,,2024-05-12,\"Przeczytane, Posiadam\",Świetna\n"+
			"Faraon,Bolesław Prus,,,,,,,,Chcę przeczytać,\n"+
			"Solaris,Stanisław Lem,9788308049037,4,,,,,,Teraz czytam,\n"+
			"Wiedźmin,Andrzej Sapkowski,,10,,,,,2023,Przeczytane,\n")
	if format != "lubimyczytac" {
		t.Fatalf("format = %s", format)
	}
	if rs[0].ReadState != "read" || rs[0].Rating != 5 || rs[0].DateRead != "2024-05-12" || rs[0].Skip != "" || rs[0].Notes != "Świetna" {
		t.Errorf("read row = %+v", rs[0])
	}
	if rs[1].Skip != "to_read" {
		t.Errorf("want-to-read row not skipped: %+v", rs[1])
	}
	if rs[2].ReadState != "partly" || rs[2].Rating != 2 || rs[2].ISBN != "9788308049037" {
		t.Errorf("currently reading = %+v", rs[2])
	}
	if rs[3].DateRead != "2023" || rs[3].Rating != 5 {
		t.Errorf("year read = %+v", rs[3])
	}
	// "Książkowy eksporter" writes Goodreads' sample header; the shelves tell
	format, rs = build(t, "export.csv", "Title, Author, ISBN, My Rating, Average Rating, Publisher, Binding, Year Published, Original Publication Year, Date Read, Date Added,Shelves, Bookshelves, My Review\n"+
		"Lalka,Bolesław Prus,,8,,,book,,,2024-05,,Przeczytane,,\n")
	if format != "lubimyczytac" || rs[0].Rating != 4 || rs[0].DateRead != "2024-05" || rs[0].Format != "book" {
		t.Errorf("Książkowy eksporter: %s %+v", format, rs[0])
	}
	// lc-export.js with goodreadsFormat: English shelves, 1–5 ratings
	format, rs = build(t, "lubimyczytac_export-2026-12-17.csv", "Title,Author,Additional Authors,ISBN,My Rating,Date Read,Shelves,Bookshelves\n"+
		"Lalka,Bolesław Prus,,,4,2024/05/12,read,ulubione\n")
	if format != "lubimyczytac" || rs[0].Rating != 4 || rs[0].DateRead != "2024-05-12" {
		t.Errorf("Goodreads mode: %s %+v", format, rs[0])
	}
}

// spec: IMP-010
func TestGoodreadsAndStoryGraph(t *testing.T) {
	format, rs := build(t, "goodreads_library_export.csv",
		"Book Id,Title,Author,Author l-f,Additional Authors,ISBN,ISBN13,My Rating,Average Rating,Publisher,Binding,Number of Pages,Year Published,Original Publication Year,Date Read,Date Added,Bookshelves,Bookshelves with positions,Exclusive Shelf,My Review,Spoiler,Private Notes,Read Count,Owned Copies\n"+
			"1,Dune (Dune Chronicles #1),Frank Herbert,\"Herbert, Frank\",,\"=\"\"0441172717\"\"\",\"=\"\"9780441172719\"\"\",5,4.25,Ace,Paperback,604,1990,1965,2020/01/02,2019/12/01,,,read,,,,1,0\n"+
			"2,Children of Dune,Frank Herbert,\"Herbert, Frank\",Brian Herbert,\"=\"\"\"\"\",\"=\"\"\"\"\",0,4,Ace,,,,,,2019/12/01,to-read,to-read (#1),to-read,,,,0,0\n")
	if format != "goodreads" {
		t.Fatalf("format = %s", format)
	}
	if r := rs[0]; r.Title != "Dune" || r.Series != "Dune Chronicles" || r.ISBN != "9780441172719" || r.Rating != 5 || r.ReadState != "read" ||
		r.DateRead != "2020-01-02" || r.Pages != 604 || r.Problem != "" {
		t.Errorf("goodreads read row = %+v", r)
	}
	if rs[1].Skip != "to_read" || rs[1].Problem != "" || len(rs[1].Authors) != 2 {
		t.Errorf("goodreads to-read row = %+v", rs[1])
	}
	format, rs = build(t, "storygraph.csv",
		"Title,Authors,Contributors,ISBN/UID,Format,Read Status,Date Added,Last Date Read,Dates Read,Read Count,Moods,Pace,Star Rating,Review,Content Warnings,Tags,Owned?\n"+
			"Solaris,Stanisław Lem,,9788308049037,paperback,read,2024/01/01,2024/02/03,2024/02/01-2024/02/03,1,,,4.5,Great,,classics,Yes\n"+
			"Eden,Stanisław Lem,,b3f8c2a1,,to-read,2024/01/01,,,0,,,,,,,No\n"+
			"Fiasko,Stanisław Lem,,sg-12345,audio,currently-reading,2024/01/01,,,0,,,,,,,Yes\n")
	if format != "storygraph" {
		t.Fatalf("format = %s", format)
	}
	if r := rs[0]; r.ISBN != "9788308049037" || r.Rating != 5 || r.ReadState != "read" || r.DateRead != "2024-02-03" || r.Notes != "Great" || r.Subjects[0] != "classics" {
		t.Errorf("storygraph row = %+v", r)
	}
	if rs[1].Skip != "to_read" || rs[2].ISBNRaw != "" || rs[2].Problem != "" || rs[2].ReadState != "partly" {
		t.Errorf("storygraph rows = %+v / %+v", rs[1], rs[2])
	}
}

// spec: IMP-010
func TestLibib(t *testing.T) {
	format, rs := build(t, "library.csv",
		"item_type,title,creators,first_name,last_name,ean_isbn13,upc_isbn10,description,publisher,publish_date,group,tags,notes,price,length,number_of_discs,number_of_players,age_group,ensemble,aspect_ratio,esrb,rating,review,review_date,status,began,completed,added,copies\n"+
			"book,Lalka,Bolesław Prus,Bolesław,Prus,9788373271890,,,PIW,1972,,powieść,,39.90,650,,,,,,,4,,,Completed,,2024-01-05,2024-01-01,2\n"+
			"music,Kind of Blue,Miles Davis,Miles,Davis,5099749522817,,,Columbia,1959,,jazz,,,46,1,,,,,,,,,Not begun,,,2024-01-01,1\n"+
			"movie,Rejs,Marek Piwowski,,,5905116011234,,,,1970,,,,,69,,,,,,,,,,,,,,\n"+
			"game,Catan,,,,,,,,,,,,,,,,,,,,,,,,,,,\n")
	if format != "libib" {
		t.Fatalf("format = %s", format)
	}
	if r := rs[0]; r.MediaType != "book" || r.Pages != 650 || r.Copy.Count != 2 || *r.Copy.PurchasePrice != 39.9 || r.ReadState != "read" || r.Rating != 4 || r.DateRead != "2024-01-05" {
		t.Errorf("book = %+v", r)
	}
	if r := rs[1]; r.MediaType != "cd" || r.Runtime != 46 || r.Problem != "" || r.ReadState != "" || r.ISBN != "5099749522817" {
		t.Errorf("music = %+v", r)
	}
	if rs[2].MediaType != "dvd" || rs[2].Runtime != 69 || rs[3].Skip != "game" {
		t.Errorf("movie, game = %+v / %+v", rs[2], rs[3])
	}
	// committed: two copies of the book, games left out, makers in their roles
	f := setup(t)
	ctx := context.Background()
	p, err := f.s.Upload(ctx, f.owner, "library.csv", []byte("item_type,title,creators,ean_isbn13,copies\nbook,Lalka,Bolesław Prus,9788373271890,2\nmusic,Kind of Blue,Miles Davis,5099749522817,1\ngame,Catan,,,1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 2 || len(p.Skipped) != 1 || p.Skipped[0].Reason != "game" {
		t.Fatalf("preview = %+v", p)
	}
	b, err := f.s.Commit(ctx, f.owner, p.Token, nil, Decisions{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Items != 2 || b.Copies != 1 || b.Skipped != 1 {
		t.Errorf("batch = %+v", b)
	}
	var n int
	f.db.R.QueryRow(`SELECT COUNT(*) FROM catalog_copy`).Scan(&n)
	if n != 3 {
		t.Errorf("copies = %d, want 3", n)
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM catalog_contributor WHERE role='artist'`).Scan(&n)
	if n != 1 {
		t.Errorf("artist = %d", n)
	}
	// Undo removes the extra copy with the items
	if _, err := f.s.Undo(ctx, f.owner, b.ID); err != nil {
		t.Fatal(err)
	}
	f.db.R.QueryRow(`SELECT COUNT(*) FROM catalog_item WHERE deleted_at IS NULL`).Scan(&n)
	if n != 0 {
		t.Errorf("items after undo = %d", n)
	}
}

// A workbook with shared strings, an ISBN typed as a number, a date cell and
// an empty column in between (My Library's XLSX export and the like).
// spec: IMP-010
func TestParseXLSX(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name, body string) {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	put("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Books" sheetId="1" r:id="rId7"/></sheets></workbook>`)
	put("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId7" Type="worksheet" Target="worksheets/books.xml"/></Relationships>`)
	put("xl/sharedStrings.xml", `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>Tytuł</t></si><si><t>Autorzy</t></si><si><t>ISBN</t></si><si><t>Data publikacji</t></si><si><r><t>Lal</t></r><r><t>ka</t></r></si><si><t>Bolesław Prus</t></si><si><t>Przeczytane</t></si></sst>`)
	put("xl/styles.xml", `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="1"><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/></numFmts><cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="164"/></cellXfs></styleSheet>`)
	put("xl/worksheets/books.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+
		`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c><c r="F1" t="s"><v>6</v></c></row>`+
		`<row r="2"><c r="A2" t="s"><v>4</v></c><c r="B2" t="s"><v>5</v></c><c r="C2"><v>9.78837327189E+12</v></c><c r="D2" s="1"><v>26299</v></c><c r="F2" t="inlineStr"><is><t>Tak</t></is></c></row>`+
		`</sheetData></worksheet>`)
	zw.Close()
	tb, err := ParseXLSX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Header) != 6 || tb.Header[5] != "Przeczytane" || tb.Header[4] != "" {
		t.Fatalf("header = %q", tb.Header)
	}
	r := tb.Rows[0]
	if r[0] != "Lalka" || r[2] != "9788373271890" || r[3] != "1972-01-01" || r[5] != "Tak" {
		t.Errorf("row = %q", r)
	}
	format, m := DetectMapping(tb, "books.xlsx")
	rs := Build(tb, m, format)
	if format != "mylibrary" || rs[0].ISBN != "9788373271890" || rs[0].Year != 1972 || !rs[0].Read {
		t.Errorf("%s %+v", format, rs[0])
	}
	if _, err := ParseXLSX([]byte("not a zip")); err == nil {
		t.Error("garbage accepted")
	}
}
