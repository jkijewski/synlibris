package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/share"
)

func testJPEG(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 120, 180))
	for y := range 180 {
		for x := range 120 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// shareEnv pairs a member's phone, turns shared lists on and fills the library.
func shareEnv(t *testing.T) (*env, string) {
	e := newEnv(t)
	tok := e.pairPhone("member", "Ola")
	ctx := context.Background()
	enableShares(t, e)
	owner := identity.Actor{Role: identity.RoleOwner, UserID: "x"}
	users, _ := e.srv.App.Identity.ListUsers(ctx)
	owner.UserID = users[0].ID
	add := func(title, media, status string, never bool, coverSrc string) {
		st := status
		if st != "borrowed" {
			st = "in_library"
		}
		it, err := e.srv.App.Catalog.Create(ctx, owner, catalog.ItemInput{MediaType: media, Title: title, Publisher: "Pub", PublishedYear: 1999,
			Notes: "secret note " + title, NeverExpose: never, Contributors: []catalog.Contributor{{Name: "Andrzej Sapkowski", Role: "author"}},
			Copy: &catalog.CopyInput{Status: &st}})
		if err != nil {
			t.Fatal(err)
		}
		if status != st {
			e.srv.App.DB.W.Exec(`UPDATE catalog_copy SET status=? WHERE item_id=?`, status, it.ID)
		}
		if coverSrc != "" {
			rel, err := e.srv.App.Media.Save(testJPEG(t))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.srv.App.DB.W.Exec(`UPDATE catalog_item SET cover_path=?, cover_source=? WHERE id=?`, rel, coverSrc, it.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("Wiedźmin", "book", "in_library", false, "openlibrary")
	add("Lent book", "book", "lent_out", false, "")
	add("Borrowed book", "book", "borrowed", false, "")
	add("Sold book", "book", "former", false, "")
	add("Precious first edition", "book", "in_library", true, "openlibrary")
	add("Kind of Blue", "vinyl", "in_library", false, "discogs")
	add("Google cover", "book", "in_library", false, "googlebooks")
	return e, tok
}

// enableShares sets a remote address and turns shared lists on.
func enableShares(t *testing.T, e *env) {
	ctx := context.Background()
	conn := e.srv.App.Settings.Connection(ctx)
	conn.RemoteAddress, conn.RemotePort, conn.SharePort, conn.SharesEnabled = "https://library.example.org", 9443, 9444, true
	b, _ := json.Marshal(conn)
	if _, err := e.srv.App.Settings.Put(ctx, "connection", b); err != nil {
		t.Fatal(err)
	}
}

// createShare makes a share from the phone; the token is only in the QR image.
func createShare(t *testing.T, e *env, tok, body string) share.Info {
	t.Helper()
	rec := e.do(e.appH, "POST", "/api/v1/shares", body, bearer(tok))
	if rec.Code != 201 {
		t.Fatalf("create share: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Share share.Info `json:"share"`
		QR    string     `json:"qr_png"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	if !strings.HasPrefix(out.QR, "data:image/png;base64,") {
		t.Fatalf("no QR image: %s", rec.Body)
	}
	// SHARE-040: the link is not in the answer as text
	if strings.Contains(rec.Body.String(), "/s/") || strings.Contains(rec.Body.String(), "library.example.org") {
		t.Fatalf("link leaked as text: %s", rec.Body)
	}
	// only a hash of the token is stored (SHARE-100)
	var hash string
	e.srv.App.DB.R.QueryRow(`SELECT token_hash FROM share_link WHERE id=?`, out.Share.ID).Scan(&hash)
	if len(hash) != 64 {
		t.Fatalf("token not stored as a hash: %q", hash)
	}
	return out.Share
}

// newTokenShare creates a share through the service to know its token.
func newTokenShare(t *testing.T, e *env, a identity.Actor, in share.CreateInput) string {
	t.Helper()
	c, err := e.srv.App.Shares.Create(context.Background(), a, in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.QRText, "https://library.example.org:9444/s/") {
		t.Fatalf("link %q is not https://<app address>:<share port>/s/<token> (SHARE-090)", c.QRText)
	}
	return strings.TrimPrefix(c.QRText, "https://library.example.org:9444/s/")
}

func memberActor(t *testing.T, e *env) identity.Actor {
	users, _ := e.srv.App.Identity.ListUsers(context.Background())
	for _, u := range users {
		if u.Role == "member" {
			return identity.Actor{UserID: u.ID, Role: u.Role, Name: u.Name}
		}
	}
	t.Fatal("no member")
	return identity.Actor{}
}

func TestShareFlow(t *testing.T) { // SHARE-010..100
	e, tok := shareEnv(t)
	// nothing valid yet: every request on the share port gets the same page (SHARE-080)
	gone := e.do(e.shareH, "GET", "/s/AAAAAAAAAAAAAAAAAAAAAA", "", nil)
	if gone.Code != 404 || !strings.Contains(gone.Body.String(), "no longer available") {
		t.Fatalf("no share: %d %s", gone.Code, gone.Body)
	}
	info := createShare(t, e, tok, `{"kind":"library","validity":"2h"}`)
	if info.Kind != "library" || info.CreatedBy != "Ola" {
		t.Fatalf("info %+v", info)
	}
	tk := newTokenShare(t, e, memberActor(t, e), share.CreateInput{Validity: "1d"})

	page := e.do(e.shareH, "GET", "/s/"+tk, "", nil)
	if page.Code != 200 || !strings.Contains(page.Body.String(), "/s/assets/share.js") {
		t.Fatalf("page: %d %s", page.Code, page.Body)
	}
	h := page.Header()
	if h.Get("X-Robots-Tag") == "" || h.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'none'") || h.Get("Set-Cookie") != "" {
		t.Fatalf("headers %v", h)
	}
	for _, a := range []string{"share.js", "share.css"} {
		if r := e.do(e.shareH, "GET", "/s/assets/"+a, "", nil); r.Code != 200 {
			t.Fatalf("asset %s: %d", a, r.Code)
		}
	}
	rec := e.do(e.shareH, "GET", "/s/"+tk+"/list.json", "", nil)
	if rec.Code != 200 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	var l share.List
	json.Unmarshal(rec.Body.Bytes(), &l)
	titles := map[string]share.Entry{}
	for _, it := range l.Items {
		titles[it.Title] = it
	}
	// defaults: in library + lent (marked), no borrowed, no former, never-expose never
	if _, ok := titles["Wiedźmin"]; !ok || !titles["Lent book"].Lent || len(l.Items) != 4 {
		t.Fatalf("items %+v", l.Items)
	}
	for _, leak := range []string{"Borrowed book", "Sold book", "Precious", "secret note", "\"id\"", "notes", "Ola", "price", "location"} {
		if strings.Contains(body, leak) {
			t.Errorf("share JSON contains %q: %s", leak, body)
		}
	}
	// internal IDs never appear (SHARE-070)
	ids := []string{}
	rows, _ := e.srv.App.DB.R.Query(`SELECT id FROM catalog_item`)
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if strings.Contains(body, id) {
			t.Fatalf("item id in share JSON")
		}
	}
	// Discogs cover → placeholder; Google cover → shown with its notice
	if titles["Kind of Blue"].Cover != 0 || titles["Wiedźmin"].Cover == 0 || titles["Google cover"].Cover == 0 {
		t.Fatalf("covers %+v", l.Items)
	}
	if !strings.Contains(strings.Join(l.Notices, " "), "Google") {
		t.Fatalf("notices %v", l.Notices)
	}
	n := titles["Wiedźmin"].Cover
	c := e.do(e.shareH, "GET", "/s/"+tk+"/c/"+itoa(n)+".jpg", "", nil)
	if c.Code != 200 || c.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("cover: %d", c.Code)
	}
	if c := e.do(e.shareH, "GET", "/s/"+tk+"/c/99.jpg", "", nil); c.Code != 404 {
		t.Fatalf("cover 99: %d", c.Code)
	}
	// the share port knows no API or web UI (SHARE-080)
	for _, p := range []string{"/api/v1/items", "/api/v1/version", "/", "/index.html"} {
		if r := e.do(e.shareH, "GET", p, "", nil); r.Code != 404 || strings.Contains(r.Body.String(), "items") {
			t.Errorf("share port %s: %d", p, r.Code)
		}
	}
	// open count, active shares (SHARE-040)
	rec = e.do(e.appH, "GET", "/api/v1/shares", "", bearer(tok))
	var act struct {
		Enabled bool         `json:"enabled"`
		Shares  []share.Info `json:"shares"`
	}
	json.Unmarshal(rec.Body.Bytes(), &act)
	if !act.Enabled || len(act.Shares) != 2 {
		t.Fatalf("active %s", rec.Body)
	}
	opened := 0
	for _, s := range act.Shares {
		opened += s.OpenCount
	}
	if opened != 1 {
		t.Fatalf("open count %d", opened)
	}
	// the owner sees all shares in the web UI and can stop them
	rec = e.web("GET", "/api/v1/shares", "", nil)
	json.Unmarshal(rec.Body.Bytes(), &act)
	if len(act.Shares) != 2 || act.Shares[0].CreatedByMe {
		t.Fatalf("owner list %s", rec.Body)
	}
	for _, s := range act.Shares {
		if r := e.web("DELETE", "/api/v1/shares/"+s.ID, "", nil); r.Code != 204 {
			t.Fatalf("stop: %d %s", r.Code, r.Body)
		}
	}
	// revoked and wrong tokens get the identical page (SHARE-100)
	newTokenShare(t, e, memberActor(t, e), share.CreateInput{Validity: "2h"}) // keep the port open
	revoked := e.do(e.shareH, "GET", "/s/"+tk, "", nil)
	wrong := e.do(e.shareH, "GET", "/s/BBBBBBBBBBBBBBBBBBBBBB", "", nil)
	if revoked.Code != wrong.Code || revoked.Body.String() != wrong.Body.String() || revoked.Code != 404 {
		t.Fatalf("revoked %d vs wrong %d", revoked.Code, wrong.Code)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestShareRules(t *testing.T) {
	e, tok := shareEnv(t)
	// a wishlist link lives 1, 7, 30 or 60 days and comes back as text for
	// Copy link (SHARE-045); "2h" is for the library only
	if r := e.do(e.appH, "POST", "/api/v1/shares", `{"kind":"wishlist","validity":"2h"}`, bearer(tok)); r.Code != 400 {
		t.Fatalf("wishlist 2h: %d", r.Code)
	}
	r0 := e.do(e.appH, "POST", "/api/v1/shares", `{"kind":"wishlist","validity":"60d"}`, bearer(tok))
	if r0.Code != 201 || !strings.Contains(r0.Body.String(), `"link":"https://library.example.org:9444/s/`) {
		t.Fatalf("wishlist: %d %s", r0.Code, r0.Body)
	}
	if r := e.do(e.appH, "POST", "/api/v1/shares", `{"validity":"60d"}`, bearer(tok)); r.Code != 400 {
		t.Fatalf("library 60d: %d", r.Code)
	}
	// phones cannot create shares on the web listener (the QR is only on the phone)
	if r := e.web("POST", "/api/v1/shares", `{}`, nil); r.Code != 404 && r.Code != 405 {
		t.Fatalf("web create: %d", r.Code)
	}
	// per-share options do not change the saved defaults (SHARE-030)
	if r := e.do(e.appH, "POST", "/api/v1/shares", `{"validity":"2h","options":{"media":["vinyl"],"lent":"hide","covers":true}}`, bearer(tok)); r.Code != 201 {
		t.Fatalf("options: %d %s", r.Code, r.Body)
	}
	r := e.do(e.appH, "GET", "/api/v1/shares/defaults", "", bearer(tok))
	if !strings.Contains(r.Body.String(), `"media":[]`) || !strings.Contains(r.Body.String(), `"validity":"evening"`) {
		t.Fatalf("defaults changed: %s", r.Body)
	}
	if r := e.do(e.appH, "PUT", "/api/v1/shares/defaults", `{"lent":"show","borrowed":true,"former":false,"media":[],"covers":false,"validity":"7d"}`, bearer(tok)); r.Code != 200 {
		t.Fatalf("put defaults: %d %s", r.Code, r.Body)
	}
	// a member cannot stop someone else's share; shares off → nothing served
	ctx := context.Background()
	users, _ := e.srv.App.Identity.ListUsers(ctx)
	owner := identity.Actor{UserID: users[0].ID, Role: identity.RoleOwner, Name: "Ada"}
	tk := newTokenShare(t, e, owner, share.CreateInput{Validity: "1d"})
	var id string
	e.srv.App.DB.R.QueryRow(`SELECT id FROM share_link WHERE created_by=?`, owner.UserID).Scan(&id)
	if r := e.do(e.appH, "DELETE", "/api/v1/shares/"+id, "", bearer(tok)); r.Code != 404 {
		t.Fatalf("member stopped owner's share: %d", r.Code)
	}
	conn := e.srv.App.Settings.Connection(ctx)
	conn.SharesEnabled = false
	b, _ := json.Marshal(conn)
	e.srv.App.Settings.Put(ctx, "connection", b)
	if r := e.do(e.shareH, "GET", "/s/"+tk, "", nil); r.Code != 404 {
		t.Fatalf("shares off but served: %d", r.Code)
	}
	if r := e.do(e.appH, "POST", "/api/v1/shares", `{}`, bearer(tok)); r.Code != 409 {
		t.Fatalf("created while off: %d", r.Code)
	}
}

func TestShareExpiry(t *testing.T) { // SHARE-020
	// created at 20:00 in Warsaw (UTC+1) with "the evening": valid until midnight
	now := time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)
	exp, err := share.Expiry(now, "evening", 60)
	if err != nil || !exp.Equal(time.Date(2026, 12, 9, 23, 0, 0, 0, time.UTC)) {
		t.Fatalf("evening ends %v", exp)
	}
	for v, d := range map[string]time.Duration{"2h": 2 * time.Hour, "1d": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": share.MaxValidity} {
		if e, _ := share.Expiry(now, v, 0); e.Sub(now) != d {
			t.Errorf("%s: %v", v, e.Sub(now))
		}
	}
	if e, _ := share.Expiry(now, "60d", 0); e.Sub(now) != share.MaxWishValidity {
		t.Errorf("60d: %v", e.Sub(now))
	}
	if _, err := share.Expiry(now, "90d", 0); err == nil {
		t.Error("90 days accepted")
	}
}

func TestShareRateLimit(t *testing.T) { // SHARE-100
	e, _ := shareEnv(t)
	newTokenShare(t, e, memberActor(t, e), share.CreateInput{Validity: "2h"})
	h := e.shareH
	for range 10 {
		r := httptest.NewRequest("GET", "/s/CCCCCCCCCCCCCCCCCCCCCC", nil)
		r.RemoteAddr = "127.0.0.1:1"
		r.Header.Set("X-Real-IP", "203.0.113.9")
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	r := httptest.NewRequest("GET", "/s/assets/share.css", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("X-Real-IP", "203.0.113.9")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 429 {
		t.Fatalf("after 10 wrong tokens: %d", rec.Code)
	}
}

func TestShareIncludes(t *testing.T) {
	o := share.DefaultOptions()
	cases := []struct {
		st        []string
		inc, lent bool
	}{
		{[]string{"in_library", "lent_out"}, true, false},
		{[]string{"lent_out"}, true, true},
		{[]string{"borrowed"}, false, false},
		{[]string{"former"}, false, false},
		{[]string{""}, false, false},
	}
	for _, c := range cases {
		if inc, lent := share.Includes(o, "book", c.st); inc != c.inc || lent != c.lent {
			t.Errorf("%v: %v %v", c.st, inc, lent)
		}
	}
	o.Media = []string{"vinyl"}
	if inc, _ := share.Includes(o, "book", []string{"in_library"}); inc {
		t.Error("media filter ignored")
	}
}
