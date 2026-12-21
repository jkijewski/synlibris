package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// LEND-030..090 end to end on both listeners; answers are checked against
// openapi.yaml by e.do.
func TestLendingFlow(t *testing.T) {
	e := newEnv(t)
	tok := e.pairPhone("member", "Ola")
	app := func(method, path, body string) map[string]any {
		t.Helper()
		r := e.do(e.appH, method, path, body, bearer(tok))
		if r.Code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, r.Code, r.Body)
		}
		var v map[string]any
		json.Unmarshal(r.Body.Bytes(), &v)
		return v
	}
	it := app("POST", "/api/v1/items", `{"media_type":"book","title":"Solaris"}`)
	id := it["id"].(string)
	// lend to a new friend from the phone, preselected period
	l := app("POST", "/api/v1/loans", `{"direction":"out","item_id":"`+id+`","friend":{"name":"Anna K.","phone":"+48 600 100 200"}}`)
	if l["state"] != "open" || l["friend_name"] != "Anna K." || l["created_by"] != "Ola" {
		t.Fatalf("loan %v", l)
	}
	lid := l["id"].(string)
	// the item shows the loan; the owner sees it on the web
	r := e.web("GET", "/api/v1/items/"+id, "", nil)
	if !strings.Contains(r.Body.String(), `"loans":[`) || !strings.Contains(r.Body.String(), `"lent_out"`) {
		t.Fatalf("item %s", r.Body)
	}
	// friends suggestions, page
	fs := app("GET", "/api/v1/friends?q=an", "")
	if len(fs["friends"].([]any)) != 1 {
		t.Fatalf("friends %v", fs)
	}
	fid := l["friend_id"].(string)
	p := app("GET", "/api/v1/friends/"+fid, "")
	if len(p["has_from_us"].([]any)) != 1 {
		t.Fatalf("page %v", p)
	}
	// texts: the phone gets no mailto, the web does when there is an email
	m := app("POST", "/api/v1/loans/"+lid+"/text", `{"kind":"lend"}`)
	if !strings.HasPrefix(m["text"].(string), "Hi Anna, enjoy Solaris!") || m["phone"] != "+48 600 100 200" || m["mailto"] != nil {
		t.Fatalf("text %v", m)
	}
	app("PATCH", "/api/v1/friends/"+fid, `{"email":"anna@example.com"}`)
	if r := e.web("POST", "/api/v1/loans/"+lid+"/text", "", nil); !strings.Contains(r.Body.String(), `"mailto":"mailto:anna@example.com`) {
		t.Fatalf("web text %s", r.Body)
	}
	// extend, due card, defaults, list
	app("POST", "/api/v1/loans/"+lid+"/extend", "")
	app("PATCH", "/api/v1/loans/"+lid, `{"due":"`+tomorrow(e)+`"}`)
	d := app("GET", "/api/v1/loans/due", "")
	if len(d["due_soon"].([]any)) != 1 {
		t.Fatalf("due %v", d)
	}
	h := app("GET", "/api/v1/home", "")
	if len(h["due_soon"].([]any)) != 1 {
		t.Fatalf("home %v", h)
	}
	if df := app("GET", "/api/v1/loans/defaults", ""); df["default_period"] != "1m" {
		t.Fatalf("defaults %v", df)
	}
	if r := e.web("PUT", "/api/v1/settings/lending", `{"default_period":"2w","due_soon_days":5}`, nil); r.Code != 200 {
		t.Fatalf("settings %d %s", r.Code, r.Body)
	}
	if ls := app("GET", "/api/v1/loans?direction=out", ""); len(ls["loans"].([]any)) != 1 {
		t.Fatalf("list %v", ls)
	}
	// scanning the item shows its open loan (LEND-040) - through the lookup's owned part
	// returned with condition
	ret := app("POST", "/api/v1/loans/"+lid+"/return", `{"condition":"good"}`)
	if ret["state"] != "returned" || ret["returned_by"] != "Ola" {
		t.Fatalf("return %v", ret)
	}
	// borrowed in, then given back
	b := app("POST", "/api/v1/loans", `{"direction":"in","item_id":"`+id+`","friend_id":"`+fid+`","due":"3m"}`)
	if r := e.do(e.appH, "POST", "/api/v1/loans", `{"direction":"out","copy_id":"`+b["copy_id"].(string)+`","friend_id":"`+fid+`"}`, bearer(tok)); r.Code != 400 || !strings.Contains(r.Body.String(), "borrowed from Anna") {
		t.Fatalf("lend on: %d %s", r.Code, r.Body)
	}
	app("POST", "/api/v1/loans/"+b["id"].(string)+"/return", "")
	// deleting the friend keeps the history
	if r := e.do(e.appH, "DELETE", "/api/v1/friends/"+fid, "", bearer(tok)); r.Code != 204 {
		t.Fatalf("delete %d %s", r.Code, r.Body)
	}
	if g := app("GET", "/api/v1/loans/"+lid, ""); g["friend_name"] != "deleted contact" {
		t.Fatalf("after delete %v", g)
	}
}

func tomorrow(e *env) string {
	return e.srv.App.Clock.Now().Local().AddDate(0, 0, 1).Format("2006-01-02")
}
