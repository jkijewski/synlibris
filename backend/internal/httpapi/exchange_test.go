package httpapi

import (
	"strings"
	"testing"
)

// EXP-010, EXP-040, EXP-120, EXP-130: the owner downloads exports, imports
// one into an empty library and clears all data, only on the web listener.
func TestExportImportClear(t *testing.T) {
	e := newEnv(t)
	if rec := e.web("POST", "/api/v1/items", `{"media_type":"book","title":"Lalka","identifiers":[{"kind":"isbn13","value":"9788306012345"}]}`, nil); rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	rec := e.web("POST", "/api/v1/export", `{"format":"json"}`, nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/zip" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="synlibris-export-`) {
		t.Fatalf("json export: %d %v", rec.Code, rec.Header())
	}
	zip := rec.Body.String()
	for _, f := range []string{"csv", "xlsx", "goodreads", "storygraph", "mylibrary", "mylibrary-pl", "libib"} {
		if rec := e.web("POST", "/api/v1/export", `{"format":"`+f+`"}`, nil); rec.Code != 200 || rec.Body.Len() < 50 {
			t.Errorf("%s export: %d", f, rec.Code)
		}
	}
	if rec := e.web("POST", "/api/v1/export", `{"format":"pdf"}`, nil); rec.Code != 400 {
		t.Errorf("unknown format: %d", rec.Code)
	}
	if rec := e.web("POST", "/api/v1/export/import", zip, nil); rec.Code != 409 {
		t.Errorf("import into a full library: %d %s", rec.Code, rec.Body)
	}
	if rec := e.web("POST", "/api/v1/library/clear", `{"confirm":"yes"}`, nil); rec.Code != 400 {
		t.Errorf("clear without DELETE: %d", rec.Code)
	}
	if rec := e.web("POST", "/api/v1/library/clear", `{"confirm":"DELETE"}`, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `-before-clear.db"`) {
		t.Fatalf("clear: %d %s", rec.Code, rec.Body)
	}
	if rec := e.web("POST", "/api/v1/export/import?dry_run=1", zip, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"library_empty":true`) {
		t.Fatalf("dry run: %d %s", rec.Code, rec.Body)
	}
	if rec := e.web("POST", "/api/v1/export/import", zip, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"imported":true`) {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if rec := e.web("GET", "/api/v1/items?q=lalka", "", nil); !strings.Contains(rec.Body.String(), "Lalka") {
		t.Errorf("after import: %s", rec.Body)
	}
	tok := e.pairPhone("member", "Ola")
	for _, p := range []string{"/api/v1/export", "/api/v1/export/import", "/api/v1/library/clear"} {
		if rec := e.do(e.appH, "POST", p, `{}`, map[string]string{"Authorization": "Bearer " + tok}); rec.Code != 404 {
			t.Errorf("app listener %s: %d", p, rec.Code)
		}
	}
}
