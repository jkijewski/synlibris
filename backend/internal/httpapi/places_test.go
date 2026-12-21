package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// CAT-080..120 end to end from the phone; answers are checked against
// openapi.yaml by e.do.
func TestPlacesSeriesValues(t *testing.T) {
	e := newEnv(t)
	tok := e.pairPhone("member", "Ola")
	app := func(method, path, body string, want int) map[string]any {
		t.Helper()
		r := e.do(e.appH, method, path, body, bearer(tok))
		if r.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, r.Code, r.Body)
		}
		var v map[string]any
		json.Unmarshal(r.Body.Bytes(), &v)
		return v
	}
	l := app("GET", "/api/v1/locations", "", 200)
	if len(l["locations"].([]any)) != 0 || l["currency"] != "PLN" {
		t.Fatalf("no places yet, PLN by default: %v", l)
	}
	it := app("POST", "/api/v1/items", `{"media_type":"book","title":"Krew elfów","series_name":"Wiedźmin","series_number":"3"}`, 201)
	id := it["id"].(string)
	cp := it["copies"].([]any)[0].(map[string]any)
	cid := cp["id"].(string)
	// Where? after adding: a new label
	r := e.do(e.appH, "PATCH", "/api/v1/copies/"+cid, `{"location":"B3","current_value":25.5,"condition":"good"}`, withMatch(bearer(tok), `"v1"`))
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"location":"B3"`) || !strings.Contains(r.Body.String(), `"currency":"PLN"`) {
		t.Fatalf("copy %d %s", r.Code, r.Body)
	}
	// Move purpose
	moved := app("POST", "/api/v1/items/"+id+"/move", `{"location":"Living room"}`, 200)
	if moved["copies"].([]any)[0].(map[string]any)["location"] != "Living room" {
		t.Fatalf("moved %v", moved)
	}
	l = app("GET", "/api/v1/locations", "", 200)
	if len(l["locations"].([]any)) != 2 {
		t.Fatalf("places %v", l)
	}
	list := app("GET", "/api/v1/items?series=wiedzmin", "", 200)
	if len(list["items"].([]any)) != 1 || list["value"].(map[string]any)["total"] != 25.5 {
		t.Fatalf("series filter and value %v", list)
	}
	sr := app("PATCH", "/api/v1/series", `{"name":"Wiedzmin","total":5}`, 200)
	if sr["missing_text"] != "1, 2" || sr["after_text"] != "4, 5" {
		t.Fatalf("series %v", sr)
	}
	all := app("GET", "/api/v1/series", "", 200)
	if len(all["series"].([]any)) != 1 {
		t.Fatalf("series list %v", all)
	}
	// the owner deletes an empty place on the web
	for _, p := range l["locations"].([]any) {
		pm := p.(map[string]any)
		want := 204
		if pm["name"] == "Living room" {
			want = 409
		}
		if r := e.web("DELETE", "/api/v1/locations/"+pm["id"].(string), "", nil); r.Code != want {
			t.Errorf("delete %v: %d %s", pm["name"], r.Code, r.Body)
		}
	}
}

func withMatch(h map[string]string, v string) map[string]string {
	out := map[string]string{"If-Match": v}
	for k, x := range h {
		out[k] = x
	}
	return out
}
