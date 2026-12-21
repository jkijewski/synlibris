package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/share"
)

const solaris = `{"item":{"media_type":"book","title":"Solaris","publisher":"Wydawnictwo Literackie","published_year":2012,"edition":"Wyd. 3",
	"contributors":[{"name":"Stanisław Lem","role":"author"}],"identifiers":[{"kind":"isbn10","value":"83-08-04941-6"}]},
	"priority":3,"note":"hardcover please","where_seen":"Empik Gdynia","price":"49 zł"}`

func TestWishlistFlow(t *testing.T) { // WISH-010, WISH-040, WISH-050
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
	w := app("POST", "/api/v1/wishlist", solaris, 201)
	wid := w["id"].(string)
	// an ISBN-10 is kept as its ISBN-13, so any form of the edition matches
	if codes := w["codes"].([]any); len(codes) != 1 || codes[0] != "9788308049419" || w["priority"].(float64) != 3 || w["in_library"] != false {
		t.Fatalf("entry %v", w)
	}
	// the same edition twice is refused
	app("POST", "/api/v1/wishlist", solaris, 409)
	// private: the owner sees only their own (empty) list and not Ola's entry
	if r := e.web("GET", "/api/v1/wishlist", "", nil); r.Code != 200 || !strings.Contains(r.Body.String(), `"entries":[]`) {
		t.Fatalf("owner list %d %s", r.Code, r.Body)
	}
	if r := e.web("GET", "/api/v1/wishlist/"+wid, "", nil); r.Code != 404 {
		t.Fatalf("owner read Ola's wish: %d", r.Code)
	}
	// the owner adds the edition: Ola's entry stays and says "now in the library",
	// and the owner is told nothing about Ola's wishes
	r := e.web("POST", "/api/v1/items", `{"media_type":"book","title":"Solaris","identifiers":[{"kind":"isbn13","value":"978-83-08-04941-9"}]}`, nil)
	if r.Code != 201 || strings.Contains(r.Body.String(), `"wishlist"`) {
		t.Fatalf("owner add: %d %s", r.Code, r.Body)
	}
	var item map[string]any
	json.Unmarshal(r.Body.Bytes(), &item)
	l := app("GET", "/api/v1/wishlist", "", 200)["entries"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["in_library"] != true {
		t.Fatalf("after owner's add %v", l)
	}
	// Ola adds a copy: "remove automatically" closes her own entry
	it := app("POST", "/api/v1/items/"+item["id"].(string)+"/copies", `{}`, 201)
	wl, _ := it["wishlist"].(map[string]any)
	if wl == nil || len(wl["closed"].([]any)) != 1 || wl["on_add"] != "remove" {
		t.Fatalf("after Ola's add %v", it["wishlist"])
	}
	if l := app("GET", "/api/v1/wishlist", "", 200)["entries"].([]any); len(l) != 0 {
		t.Fatalf("still open %v", l)
	}
	closed := app("GET", "/api/v1/wishlist?state=closed", "", 200)["entries"].([]any)
	if len(closed) != 1 || closed[0].(map[string]any)["closed_reason"] != "got" {
		t.Fatalf("closed %v", closed)
	}
	// one tap brings it back
	if v := app("POST", "/api/v1/wishlist/"+wid+"/restore", "", 200); v["closed_at"] != nil {
		t.Fatalf("restore %v", v)
	}
	// a borrowed copy does not count
	app("POST", "/api/v1/items/"+item["id"].(string)+"/copies", `{"status":"borrowed"}`, 201)
	if l := app("GET", "/api/v1/wishlist", "", 200)["entries"].([]any); len(l) != 1 {
		t.Fatalf("closed by a borrowed copy %v", l)
	}
	// another edition with the same title and author: asked, never closed
	it = app("POST", "/api/v1/items", `{"media_type":"book","title":"Solaris","contributors":[{"name":"Stanislaw Lem","role":"author"}],"identifiers":[{"kind":"isbn13","value":"9788375780647"}]}`, 201)
	wl, _ = it["wishlist"].(map[string]any)
	if wl == nil || len(wl["ask"].([]any)) != 1 || len(wl["closed"].([]any)) != 0 {
		t.Fatalf("other edition %v", it["wishlist"])
	}
	// "ask": the same edition is asked about, not closed
	if r := e.web("PUT", "/api/v1/settings/wishlist", `{"on_add":"ask"}`, nil); r.Code != 200 {
		t.Fatalf("settings %d %s", r.Code, r.Body)
	}
	it = app("POST", "/api/v1/items/"+item["id"].(string)+"/copies", `{}`, 201)
	wl, _ = it["wishlist"].(map[string]any)
	if wl == nil || len(wl["ask"].([]any)) != 1 || len(wl["closed"].([]any)) != 0 {
		t.Fatalf("ask %v", it["wishlist"])
	}
	// "keep": nothing is said
	e.web("PUT", "/api/v1/settings/wishlist", `{"on_add":"keep"}`, nil)
	if it = app("POST", "/api/v1/items/"+item["id"].(string)+"/copies", `{}`, 201); it["wishlist"] != nil {
		t.Fatalf("keep %v", it["wishlist"])
	}
	// edit, then add to the library from the wishlist
	if v := app("PATCH", "/api/v1/wishlist/"+wid, `{"priority":1,"price":""}`, 200); v["priority"].(float64) != 1 || v["price"] != nil {
		t.Fatalf("patch %v", v)
	}
	app("PATCH", "/api/v1/wishlist/"+wid, `{"priority":4}`, 400)
	got := app("POST", "/api/v1/wishlist/"+wid+"/to-library", "", 201)
	if got["id"] != item["id"] {
		t.Fatalf("to library made a new item %v", got["id"])
	}
	if v := app("GET", "/api/v1/wishlist/"+wid, "", 200); v["closed_reason"] != "got" || v["closed_item_id"] != item["id"] {
		t.Fatalf("after to-library %v", v)
	}
	app("POST", "/api/v1/wishlist/"+wid+"/to-library", "", 409)
	app("POST", "/api/v1/wishlist/"+wid+"/close", `{"reason":"lost"}`, 400)
	// wishes stay out of the family history
	var n int
	e.srv.App.DB.R.QueryRow(`SELECT COUNT(*) FROM audit_change WHERE entity LIKE 'wish%'`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d wishlist changes in the history", n)
	}
}

func TestWishlistShare(t *testing.T) { // SHARE-045, SHARE-050
	e := newEnv(t)
	tok := e.pairPhone("member", "Ola")
	enableShares(t, e)
	if r := e.do(e.appH, "POST", "/api/v1/wishlist", solaris, bearer(tok)); r.Code != 201 {
		t.Fatalf("add %d %s", r.Code, r.Body)
	}
	film := `{"item":{"media_type":"dvd","title":"Stalker","contributors":[{"name":"Andrei Tarkovsky","role":"director"}]},"priority":1}`
	if r := e.do(e.appH, "POST", "/api/v1/wishlist", film, bearer(tok)); r.Code != 201 {
		t.Fatalf("add film %d %s", r.Code, r.Body)
	}
	users, _ := e.srv.App.Identity.ListUsers(context.Background())
	var ola identity.Actor
	for _, u := range users {
		if u.Name == "Ola" {
			ola = identity.Actor{UserID: u.ID, Role: u.Role, Name: u.Name}
		}
	}
	tk := newTokenShare(t, e, ola, share.CreateInput{Kind: share.KindWishlist, Validity: "7d"})
	r := e.do(e.shareH, "GET", "/s/"+tk+"/list.json", "", nil)
	if r.Code != 200 {
		t.Fatalf("list %d", r.Code)
	}
	body := r.Body.String()
	for _, want := range []string{`"title":"Ola's wishlist"`, `"code":"9788308049419"`, `"buy":"https://www.google.com/search?q=9788308049419"`,
		`"note":"hardcover please"`, `"priority":3`, `"edition":"Wyd. 3"`, `"buy":"https://www.google.com/search?q=Stalker+Andrei+Tarkovsky"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	// private fields never leave the NAS
	for _, leak := range []string{"Empik", "49 z", "where_seen", "price", "created_at"} {
		if strings.Contains(body, leak) {
			t.Errorf("leaked %q: %s", leak, body)
		}
	}
	// highest priority first
	if strings.Index(body, "Solaris") > strings.Index(body, "Stalker") {
		t.Errorf("order %s", body)
	}
}
