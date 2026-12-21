package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/app"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/settings"
)

type env struct {
	t      *testing.T
	srv    *Server
	appH   http.Handler
	webH   http.Handler
	shareH http.Handler
	cookie *http.Cookie
	csrf   string
	logs   *bytes.Buffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	dir := t.TempDir()
	a, err := app.New(context.Background(), app.Config{DataDir: dir + "/data", VarDir: dir + "/var"}, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	if err := a.Identity.SetOwner(context.Background(), "Ada", "correct horse"); err != nil {
		t.Fatal(err)
	}
	s := &Server{App: a, Log: log}
	e := &env{t: t, srv: s, appH: s.Handler(KindApp), webH: s.Handler(KindWeb), shareH: s.Handler(KindShare), logs: logs}
	// owner signs in on the web listener
	rec := e.do(e.webH, "POST", "/api/v1/auth/login", `{"name":"Ada","password":"correct horse"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			e.cookie = c
		}
	}
	var body struct {
		CSRF string `json:"csrf_token"`
	}
	json.Unmarshal(rec.Body.Bytes(), &body)
	e.csrf = body.CSRF
	return e
}

func (e *env) do(h http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, path, rd)
	r.RemoteAddr = "127.0.0.1:40000" // the listeners are on loopback (behind DSM)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	checkResponse(e.t, method, path, rec.Code, rec.Header(), rec.Body.Bytes())
	return rec
}

// web sends an owner request on the web listener.
func (e *env) web(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	if hdr == nil {
		hdr = map[string]string{}
	}
	hdr["Cookie"] = sessionCookie + "=" + e.cookie.Value
	hdr["X-CSRF-Token"] = e.csrf
	return e.do(e.webH, method, path, body, hdr)
}

// pairPhone creates a user with the role and pairs a phone; returns its token.
func (e *env) pairPhone(role, name string) string {
	e.t.Helper()
	ctx := context.Background()
	conn, _ := json.Marshal(settings.Connection{LocalAddress: "https://nas.example", LocalPort: 9443, RemotePort: 9443, SharePort: 8443,
		CertFingerprint: strings.TrimSuffix(strings.Repeat("AB:", 32), ":")})
	if _, err := e.srv.App.Settings.Put(ctx, "connection", conn); err != nil {
		e.t.Fatal(err)
	}
	uid := ""
	if role == "owner" {
		users, _ := e.srv.App.Identity.ListUsers(ctx)
		uid = users[0].ID
	} else {
		u, err := e.srv.App.Identity.CreateUser(ctx, identity.UserInput{Role: &role, Name: &name})
		if err != nil {
			e.t.Fatal(err)
		}
		uid = u.ID
	}
	rec := e.web("POST", "/api/v1/users/"+uid+"/pairing-codes", "", nil)
	if rec.Code != 201 {
		e.t.Fatalf("pairing code: %d %s", rec.Code, rec.Body)
	}
	var pc struct {
		Payload PairingPayload `json:"payload"`
		QR      string         `json:"qr_png"`
	}
	json.Unmarshal(rec.Body.Bytes(), &pc)
	if !strings.HasPrefix(pc.QR, "data:image/png;base64,") || pc.Payload.Code == "" {
		e.t.Fatalf("bad pairing response %s", rec.Body)
	}
	rec = e.do(e.appH, "POST", "/api/v1/auth/pair", `{"code":"`+pc.Payload.Code+`","device_name":"Test phone"}`, nil)
	if rec.Code != 201 {
		e.t.Fatalf("pair: %d %s", rec.Code, rec.Body)
	}
	var p identity.Paired
	json.Unmarshal(rec.Body.Bytes(), &p)
	// the code works once (ACC-060)
	if again := e.do(e.appH, "POST", "/api/v1/auth/pair", `{"code":"`+pc.Payload.Code+`","device_name":"x"}`, nil); again.Code < 400 {
		e.t.Fatalf("pairing code reused: %d", again.Code)
	}
	return p.Token
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

func TestAppPortServesOnlyTheAPI(t *testing.T) { // ACC-090
	e := newEnv(t)
	for _, p := range []string{"/", "/index.html", "/login"} {
		if rec := e.do(e.appH, "GET", p, "", nil); rec.Code != 404 {
			t.Errorf("app port %s: %d", p, rec.Code)
		}
	}
	if rec := e.do(e.appH, "POST", "/api/v1/auth/login", `{"name":"Ada","password":"correct horse"}`, nil); rec.Code != 404 && rec.Code != 405 {
		t.Errorf("login on app port: %d", rec.Code)
	}
	if rec := e.do(e.appH, "GET", "/api/v1/version", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"api_version":"1.14"`) {
		t.Errorf("version: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do(e.shareH, "GET", "/api/v1/version", "", nil); rec.Code != 404 {
		t.Errorf("share port serves API: %d", rec.Code)
	}
	if rec := e.do(e.appH, "GET", "/api/v1/items", "", nil); rec.Code != 401 {
		t.Errorf("no token: %d", rec.Code)
	}
}

func TestWebNeedsCSRF(t *testing.T) {
	e := newEnv(t)
	rec := e.do(e.webH, "POST", "/api/v1/items", `{"media_type":"book","title":"X"}`, map[string]string{"Cookie": sessionCookie + "=" + e.cookie.Value})
	if rec.Code != 403 {
		t.Fatalf("missing CSRF: %d", rec.Code)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("no CSP header")
	}
	if rec := e.web("POST", "/api/v1/items", `{"media_type":"book","title":"X"}`, nil); rec.Code != 201 {
		t.Fatalf("with CSRF: %d %s", rec.Code, rec.Body)
	}
}

func TestRolesAndPairing(t *testing.T) { // FAM-010, ACC-060, ACC-070
	e := newEnv(t)
	member := e.pairPhone("member", "Ola")
	if _, err := e.srv.App.Identity.CreateUser(context.Background(), identity.UserInput{Role: new("guest"), Name: new("Ania")}); err == nil {
		t.Error("guest account created") // guests withdrawn (FAM-030)
	}

	rec := e.do(e.appH, "POST", "/api/v1/items", `{"media_type":"book","title":"Lalka"}`, bearer(member))
	if rec.Code != 201 {
		t.Fatalf("member creates item: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do(e.appH, "GET", "/api/v1/items?q=lalka", "", bearer(member)); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Lalka") {
		t.Errorf("member lists: %d %s", rec.Code, rec.Body)
	}
	// owner-only endpoints are not on the app port at all
	if rec := e.do(e.appH, "GET", "/api/v1/users", "", bearer(member)); rec.Code != 404 && rec.Code != 405 {
		t.Errorf("users on app port: %d", rec.Code)
	}
	// unpair self, then the token stops working
	if rec := e.do(e.appH, "DELETE", "/api/v1/devices/self", "", bearer(member)); rec.Code != 204 {
		t.Fatalf("unpair self: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do(e.appH, "GET", "/api/v1/items", "", bearer(member)); rec.Code != 401 {
		t.Errorf("token after unpair: %d", rec.Code)
	}
}

func TestIdempotencyAndPrecondition(t *testing.T) { // NFR-110, NFR-120
	e := newEnv(t)
	tok := e.pairPhone("owner", "")
	h := bearer(tok)
	h["Idempotency-Key"] = "scan-1"
	a := e.do(e.appH, "POST", "/api/v1/items", `{"media_type":"book","title":"Potop"}`, h)
	b := e.do(e.appH, "POST", "/api/v1/items", `{"media_type":"book","title":"Potop"}`, h)
	if a.Code != 201 || b.Code != 201 || b.Header().Get("Idempotent-Replay") != "true" {
		t.Fatalf("idempotency: %d %d %v", a.Code, b.Code, b.Header())
	}
	var it struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
	}
	json.Unmarshal(a.Body.Bytes(), &it)
	var it2 struct {
		ID string `json:"id"`
	}
	json.Unmarshal(b.Body.Bytes(), &it2)
	if it.ID == "" || it.ID != it2.ID {
		t.Fatalf("replay returned another item: %s %s", it.ID, it2.ID)
	}
	if rec := e.do(e.appH, "GET", "/api/v1/items?q=potop", "", bearer(tok)); strings.Count(rec.Body.String(), `"Potop"`) != 1 {
		t.Errorf("duplicate created: %s", rec.Body)
	}
	etag := a.Header().Get("ETag")
	patch := func(tag string) int {
		hh := bearer(tok)
		if tag != "" {
			hh["If-Match"] = tag
		}
		return e.do(e.appH, "PATCH", "/api/v1/items/"+it.ID, `{"notes":"x"}`, hh).Code
	}
	if c := patch(""); c != 400 {
		t.Errorf("no If-Match: %d", c)
	}
	if c := patch(etag); c != 200 {
		t.Errorf("good If-Match: %d", c)
	}
	if c := patch(etag); c != 412 {
		t.Errorf("stale If-Match: %d", c)
	}
}

func TestLogsHoldNoSecrets(t *testing.T) { // NFR-070
	e := newEnv(t)
	tok := e.pairPhone("member", "Ola")
	e.do(e.appH, "GET", "/api/v1/items", "", bearer(tok))
	e.do(e.appH, "GET", "/api/v1/items", "", bearer("wrong-token"))
	e.web("POST", "/api/v1/users", `{"role":"member","name":"Ewa","email":"ewa@example.org"}`, nil)
	out := e.logs.String()
	for _, secret := range []string{tok, "wrong-token", e.cookie.Value, e.csrf, "correct horse", "ewa@example.org"} {
		if strings.Contains(out, secret) {
			t.Errorf("log contains %q", secret)
		}
	}
	if !strings.Contains(out, `"path":"/api/v1/items"`) {
		t.Error("request log missing")
	}
}

func TestSessionCookieScopedToAlias(t *testing.T) {
	e := newEnv(t)
	if e.cookie.Path != "/" {
		t.Errorf("direct login cookie path %q", e.cookie.Path)
	}
	rec := e.do(e.webH, "POST", "/synlibris/api/v1/auth/login", `{"name":"Ada","password":"correct horse"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("login: %d", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie && c.Path != "/synlibris/" {
			t.Errorf("alias login cookie path %q, want /synlibris/", c.Path)
		}
	}
}

func TestHealthDetailsOnlyLocalOrOwner(t *testing.T) {
	e := newEnv(t)
	full := func(rec *httptest.ResponseRecorder) bool { return strings.Contains(rec.Body.String(), `"database"`) }
	// through the proxy (not loopback), no owner: status only
	if rec := e.do(e.appH, "GET", "/api/v1/health", "", map[string]string{"X-Forwarded-For": "203.0.113.9"}); full(rec) {
		t.Errorf("anonymous proxied request saw details: %s", rec.Body)
	}
	// the owner sees details
	if rec := e.web("GET", "/api/v1/health", "", nil); !full(rec) {
		t.Errorf("owner did not see details: %s", rec.Body)
	}
	// start-stop-status on the NAS itself
	r := httptest.NewRequest("GET", "/api/v1/health", nil)
	r.RemoteAddr = "127.0.0.1:5555"
	rec := httptest.NewRecorder()
	e.webH.ServeHTTP(rec, r)
	if !full(rec) {
		t.Errorf("local health check lacks details: %s", rec.Body)
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	rec = httptest.NewRecorder()
	e.webH.ServeHTTP(rec, r)
	if full(rec) {
		t.Errorf("forwarded request saw details: %s", rec.Body)
	}
}

func TestWebUIHomeNetworkOnly(t *testing.T) { // WEB-010
	e := newEnv(t)
	cases := []struct {
		name   string
		remote string
		hdr    map[string]string
		ok     bool
	}{
		{"NAS itself", "127.0.0.1:1", nil, true},
		{"LAN through DSM", "127.0.0.1:1", map[string]string{"X-Real-IP": "192.168.1.20", "X-Forwarded-For": "192.168.1.20"}, true},
		{"LAN, only X-Forwarded-For", "127.0.0.1:1", map[string]string{"X-Forwarded-For": "10.0.0.5"}, true},
		{"IPv6 ULA", "127.0.0.1:1", map[string]string{"X-Real-IP": "fd00::5"}, true},
		{"internet through DSM", "127.0.0.1:1", map[string]string{"X-Real-IP": "203.0.113.9", "X-Forwarded-For": "203.0.113.9"}, false},
		{"internet, spoofed first X-Forwarded-For", "127.0.0.1:1", map[string]string{"X-Forwarded-For": "192.168.1.20, 203.0.113.9"}, false},
		{"internet, spoofed X-Real-IP", "127.0.0.1:1", map[string]string{"X-Real-IP": "192.168.1.20", "X-Forwarded-For": "203.0.113.9"}, false},
		{"garbage header", "127.0.0.1:1", map[string]string{"X-Real-IP": "nope"}, false},
		{"unknown proxy", "127.0.0.1:1", map[string]string{"Forwarded": "for=203.0.113.9"}, false},
		{"direct public peer", "203.0.113.9:1", nil, false},
	}
	for _, c := range cases {
		for _, p := range []string{"/synlibris/", "/api/v1/auth/me", "/api/v1/health"} {
			r := httptest.NewRequest("GET", p, nil)
			r.RemoteAddr = c.remote
			r.Header.Set("Cookie", sessionCookie+"="+e.cookie.Value)
			for k, v := range c.hdr {
				r.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			e.webH.ServeHTTP(rec, r)
			if got := rec.Code != 403; got != c.ok {
				t.Errorf("%s %s: status %d", c.name, p, rec.Code)
			}
		}
	}
	// the app port is not limited: phones use it away from home (APP-015)
	r := httptest.NewRequest("GET", "/api/v1/version", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("X-Real-IP", "203.0.113.9")
	rec := httptest.NewRecorder()
	e.appH.ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Errorf("app port from the internet: %d", rec.Code)
	}
}

func TestPlainHTTPAtHome(t *testing.T) { // WEB-010
	e := newEnv(t)
	login := func(hdr map[string]string) *http.Cookie {
		t.Helper()
		rec := e.do(e.webH, "POST", "/synlibris/api/v1/auth/login", `{"name":"Ada","password":"correct horse"}`, hdr)
		if rec.Code != 200 {
			t.Fatalf("login: %d", rec.Code)
		}
		for _, c := range rec.Result().Cookies() {
			if c.Name == sessionCookie || c.Name == httpSessionCookie {
				if (c.Name == httpSessionCookie) == c.Secure {
					t.Errorf("cookie %s Secure=%v: HTTPS sessions use %s, HTTP ones %s", c.Name, c.Secure, sessionCookie, httpSessionCookie)
				}
				return c
			}
		}
		t.Fatal("no session cookie")
		return nil
	}
	version := func() map[string]any {
		var v map[string]any
		json.Unmarshal(e.do(e.webH, "GET", "/synlibris/api/v1/version", "", nil).Body.Bytes(), &v)
		return v
	}
	httpOrigin := map[string]string{"Origin": "http://192.168.1.10"}
	// off (the default): always HTTPS-only, and the web UI switches to HTTPS
	if !login(httpOrigin).Secure {
		t.Error("plain HTTP not allowed: cookie must be Secure")
	}
	if _, ok := version()["web_plain_http"]; ok {
		t.Error("version must not offer plain HTTP by default")
	}
	conn := e.srv.App.Settings.Connection(context.Background())
	conn.WebPlainHTTP = true
	b, _ := json.Marshal(conn)
	if rec := e.web("PUT", "/api/v1/settings/connection", string(b), nil); rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	if version()["web_plain_http"] != true {
		t.Error("version must say web_plain_http when allowed")
	}
	if login(httpOrigin).Secure {
		t.Error("allowed and opened over http: cookie must not be Secure")
	}
	if !login(map[string]string{"Origin": "https://192.168.1.10"}).Secure {
		t.Error("opened over https: cookie must stay Secure")
	}
	if login(map[string]string{"X-Forwarded-Proto": "http", "Origin": "https://192.168.1.10"}).Secure {
		t.Error("X-Forwarded-Proto wins over Origin")
	}
	if !login(nil).Secure {
		t.Error("scheme unknown: cookie must stay Secure")
	}
	// an HTTP session works next to an older HTTPS one (browsers keep the
	// Secure cookie but never send it over HTTP)
	hc := login(httpOrigin)
	rec := e.do(e.webH, "GET", "/synlibris/api/v1/auth/me", "", map[string]string{"Cookie": hc.Name + "=" + hc.Value})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "csrf_token") {
		t.Errorf("me with the HTTP session: %d %s", rec.Code, rec.Body)
	}
	both := sessionCookie + "=stale; " + hc.Name + "=" + hc.Value
	if rec := e.do(e.webH, "GET", "/synlibris/api/v1/auth/me", "", map[string]string{"Cookie": both}); rec.Code != 200 {
		t.Errorf("a stale HTTPS cookie must not hide a valid HTTP one: %d", rec.Code)
	}
	var me struct {
		CSRF string `json:"csrf_token"`
	}
	json.Unmarshal(rec.Body.Bytes(), &me)
	rec = e.do(e.webH, "POST", "/synlibris/api/v1/auth/logout", "", map[string]string{"Cookie": hc.Name + "=" + hc.Value, "X-CSRF-Token": me.CSRF})
	cleared := map[string]bool{}
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			cleared[c.Name] = true
		}
	}
	if rec.Code != 204 || !cleared[sessionCookie] || !cleared[httpSessionCookie] {
		t.Errorf("logout: %d, cleared %v", rec.Code, cleared)
	}
}

// spec: EXP-070 (the warning reaches the owner's phone, and only that phone)
func TestBackupWarningOnTheOwnersPhone(t *testing.T) {
	e := newEnv(t)
	health := func(tok string) map[string]any {
		t.Helper()
		// through DSM's reverse proxy, as phones always come
		rec := e.do(e.appH, "GET", "/api/v1/health", "", map[string]string{"Authorization": "Bearer " + tok, "X-Real-IP": "192.168.1.20"})
		var h map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
			t.Fatalf("health: %d %s", rec.Code, rec.Body)
		}
		return h
	}
	// a new library has no checked copy yet: that is a warning
	b, _ := health(e.pairPhone("owner", ""))["backup"].(map[string]any)
	if w, _ := b["warning"].(string); w == "" {
		t.Errorf("owner's phone: no backup warning in %v", b)
	}
	if _, ok := health(e.pairPhone("member", "Ola"))["backup"]; ok {
		t.Error("a family member's phone must not get backup details")
	}
}
