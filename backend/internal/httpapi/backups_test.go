package httpapi

import (
	"strings"
	"testing"
)

// EXP-070: the owner sees the snapshots and can make one; phones cannot.
func TestBackupsListAndMake(t *testing.T) {
	e := newEnv(t)
	if rec := e.web("GET", "/api/v1/backups", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"backups":[]`) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	rec := e.web("POST", "/api/v1/backups", "", nil)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"integrity":"ok"`) || !strings.Contains(rec.Body.String(), `"reason":"manual"`) {
		t.Fatalf("make: %d %s", rec.Code, rec.Body)
	}
	rec = e.web("GET", "/api/v1/backups", "", nil)
	if !strings.Contains(rec.Body.String(), `"last_good"`) {
		t.Fatalf("status: %s", rec.Body)
	}
	tok := e.pairPhone("member", "Ola")
	if rec := e.do(e.appH, "GET", "/api/v1/backups", "", map[string]string{"Authorization": "Bearer " + tok}); rec.Code != 404 {
		t.Fatalf("app listener: %d", rec.Code)
	}
}
