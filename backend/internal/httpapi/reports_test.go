package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// SRCH-060..100: the Reports page's reports, their links into the library
// list and their CSV/XLSX downloads (owner, web only).
func TestReports(t *testing.T) {
	e := newEnv(t)
	web := func(method, path, body string, want int) map[string]any {
		t.Helper()
		r := e.web(method, path, body, nil)
		if r.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, r.Code, r.Body)
		}
		var v map[string]any
		json.Unmarshal(r.Body.Bytes(), &v)
		return v
	}
	a := web("POST", "/api/v1/items", `{"media_type":"book","title":"Lalka","language":"pol","published_year":1890,
		"contributors":[{"name":"Bolesław Prus","role":"author"}],"extra":{"genres":["Powieść polska"]},
		"identifiers":[{"kind":"isbn13","value":"9788373271890"}]}`, 201)
	web("POST", "/api/v1/items", `{"media_type":"book","title":"Faraon","language":"pol","published_year":1897,
		"contributors":[{"name":"Boleslaw Prus","role":"author"}],"extra":{"genres":["powieść  polska","Powieść historyczna"]}}`, 201)
	web("POST", "/api/v1/items", `{"media_type":"cd","title":"Kind of Blue","language":"eng"}`, 201)

	rows := func(rep map[string]any) []any { return rep["rows"].([]any) }
	cells := func(row any) []any { return row.(map[string]any)["cells"].([]any) }

	g := web("GET", "/api/v1/reports/genre", "", 200)
	if len(rows(g)) != 3 || cells(rows(g)[0])[0] != "Powieść polska" || cells(rows(g)[0])[1] != 2.0 || cells(rows(g)[2])[0] != "No genre" {
		t.Fatalf("genre %v", g)
	}
	if l := web("GET", "/api/v1/items?genre=powiesc+polska", "", 200); len(l["items"].([]any)) != 2 {
		t.Fatalf("genre link %v", l)
	}
	if l := web("GET", "/api/v1/items?genre=none", "", 200); len(l["items"].([]any)) != 1 {
		t.Fatalf("no genre link %v", l)
	}
	y := web("GET", "/api/v1/reports/year?media=family:book", "", 200)
	if len(rows(y)) != 1 || cells(rows(y)[0])[0] != "1890s" || len(rows(y)[0].(map[string]any)["children"].([]any)) != 2 {
		t.Fatalf("year %v", y)
	}
	lang := web("GET", "/api/v1/reports/language", "", 200)
	if cells(rows(lang)[0])[0] != "Polish" || cells(rows(lang)[1])[0] != "English" {
		t.Fatalf("language %v", lang)
	}
	p := web("GET", "/api/v1/reports/people", "", 200)
	if len(rows(p)) != 1 || cells(rows(p)[0])[1] != 2.0 {
		t.Fatalf("people (two spellings, one person) %v", p)
	}
	if l := web("GET", "/api/v1/items?person=boleslaw+prus", "", 200); len(l["items"].([]any)) != 2 {
		t.Fatalf("person link %v", l)
	}
	m := web("GET", "/api/v1/reports/missing", "", 200)
	if len(rows(m)) != 3 || !strings.Contains(m["note"].(string), "without ISBN/EAN: 2") {
		t.Fatalf("missing %v", m)
	}
	if l := web("GET", "/api/v1/items?missing=code", "", 200); len(l["items"].([]any)) != 2 {
		t.Fatalf("missing link %v", l)
	}
	md := web("GET", "/api/v1/reports/media", "", 200)
	if cells(rows(md)[0])[1] != "Book" || cells(rows(md)[0])[2] != 2.0 {
		t.Fatalf("media %v", md)
	}
	month := e.srv.App.Clock.Now().UTC().Format("2006-01")
	if l := web("GET", "/api/v1/items?added="+month+"&year=none", "", 200); len(l["items"].([]any)) != 1 {
		t.Fatalf("added + no year %v", l)
	}

	// loans: lent out now, with the friend, and per friend
	web("POST", "/api/v1/loans", `{"direction":"out","item_id":"`+a["id"].(string)+`","friend":{"name":"Anna K."}}`, 201)
	lo := web("GET", "/api/v1/reports/lent_out", "", 200)
	if len(rows(lo)) != 1 || cells(rows(lo)[0])[2] != "Anna K." {
		t.Fatalf("lent out %v", lo)
	}
	if b := web("GET", "/api/v1/reports/borrowed", "", 200); len(rows(b)) != 0 {
		t.Fatalf("borrowed %v", b)
	}
	if b := web("GET", "/api/v1/reports/lent_out?media=family:music", "", 200); len(rows(b)) != 0 {
		t.Fatalf("lent out, music only %v", b)
	}
	fr := web("GET", "/api/v1/reports/friends", "", 200)
	if len(rows(fr)) != 1 || cells(rows(fr)[0])[1] != 1.0 {
		t.Fatalf("friends %v", fr)
	}

	// downloads
	r := e.web("GET", "/api/v1/reports/genre?format=csv", "", nil)
	if r.Code != 200 || !strings.HasPrefix(r.Body.String(), "\uFEFFGenre,Items\n") || !strings.Contains(r.Header().Get("Content-Disposition"), "synlibris-report-genre-") {
		t.Fatalf("csv %d %q %v", r.Code, r.Body.String(), r.Header())
	}
	r = e.web("GET", "/api/v1/reports/year?format=xlsx", "", nil)
	if r.Code != 200 || !strings.HasPrefix(r.Body.String(), "PK") {
		t.Fatalf("xlsx %d", r.Code)
	}
	if r := e.web("GET", "/api/v1/reports/nope", "", nil); r.Code != 404 {
		t.Fatalf("unknown report %d", r.Code)
	}
	// not on the phone
	tok := e.pairPhone("member", "Ola")
	if r := e.do(e.appH, "GET", "/api/v1/reports/genre", "", bearer(tok)); r.Code != 404 && r.Code != 405 {
		t.Fatalf("phone %d", r.Code)
	}
}
