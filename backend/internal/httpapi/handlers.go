package httpapi

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/app"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/share"
)

// ---- version, health, auth

func (s *Server) version(w http.ResponseWriter, r *http.Request, _ identity.Actor) error {
	v := map[string]any{"api_version": app.APIVersion, "oldest_compatible_api_version": app.OldestAPIVersion, "package_version": app.Version}
	if s.App.Settings.WebPlainHTTP(r.Context()) {
		v["web_plain_http"] = true // WEB-010: the web UI stays on plain HTTP at home
	}
	if s.App.Settings.DebugAllowed {
		v["test_build"] = true // NFR-200: the web UI shows Settings → Debug only then
	}
	writeJSON(w, 200, v)
	return nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	h := s.App.Health(r.Context())
	if !a.IsOwner() && !directLocal(r) {
		// Through a reverse proxy (the app port or the /synlibris alias, both
		// reachable from the internet when ports are forwarded), only the
		// owner sees details; others get the overall status (NFR-140).
		h = app.Health{Status: h.Status, APIVersion: h.APIVersion}
	}
	status := 200
	if h.Status == "error" {
		status = 503
	}
	writeJSON(w, status, h)
	return nil
}

// directLocal reports whether a request came straight to the loopback
// listener, not through DSM's reverse proxy: start-stop-status and
// "synlibrisd health" on the NAS itself.
func directLocal(r *http.Request) bool {
	for _, h := range []string{"X-Forwarded-For", "X-Real-IP", "Forwarded", "X-Forwarded-Host", "X-Forwarded-Proto"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// secureCookie reports whether the session cookie gets the Secure flag
// (HTTPS only). It is left off only when the owner allowed plain HTTP at home
// (WEB-010) and the browser came over plain HTTP: then a Secure cookie would
// never be stored and sign-in could not work. The scheme comes from DSM's
// X-Forwarded-Proto when present, otherwise from the Origin header that
// browsers send with every sign-in (a POST).
func (s *Server) secureCookie(r *http.Request) bool {
	if !s.App.Settings.WebPlainHTTP(r.Context()) {
		return true
	}
	if p := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))); p != "" {
		return p != "http"
	}
	if u, err := url.Parse(r.Header.Get("Origin")); err == nil && u.Scheme != "" {
		return u.Scheme != "http"
	}
	return true
}

// ownPageRequest refuses a sign-in started by another website (ACC-020): it
// could not succeed unnoticed, but its wrong passwords would count towards the
// lockout. A page of another origin can send application/json only after a
// CORS preflight, which SynLibris never answers; browsers that send
// Sec-Fetch-Site (HTTPS pages) also say so themselves.
func ownPageRequest(r *http.Request) bool {
	ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || ct != "application/json" {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return true
	}
	return false
}

func (s *Server) login(w http.ResponseWriter, r *http.Request, _ identity.Actor) error {
	if !ownPageRequest(r) {
		return platform.Forbidden("Sign in on the SynLibris page itself.")
	}
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	source := ""
	if ip := clientIP(r); ip != nil {
		source = ip.String()
	}
	sess, err := s.App.Identity.Login(r.Context(), in.Name, in.Password, source)
	if err != nil {
		return err
	}
	name, secure := sessionCookie, s.secureCookie(r)
	if !secure {
		name = httpSessionCookie
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: sess.Token, Path: cookiePath(r), HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
		MaxAge: int(identity.SessionLifetime.Seconds())})
	writeJSON(w, 200, map[string]any{"user": sess.User, "csrf_token": sess.CSRF})
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ identity.Actor) error {
	for _, tok := range sessionCookies(r) {
		_ = s.App.Identity.Logout(r.Context(), tok)
	}
	// clear both cookies at the current path and at "/" (sessions from 0.1.0-8 and older)
	for _, p := range []string{cookiePath(r), "/"} {
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: p, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		http.SetCookie(w, &http.Cookie{Name: httpSessionCookie, Value: "", Path: p, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		if p == "/" {
			break
		}
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	out := map[string]any{"user_id": a.UserID, "name": a.Name, "role": a.Role, "device_id": a.DeviceID}
	if _, csrf, ok := s.webSession(r.Context(), r); ok {
		out["csrf_token"] = csrf
	}
	if s.App.Settings.DebugMode(r.Context()) {
		out["debug"] = true // NFR-200: apps show timings and error details
	}
	conn := s.App.Settings.Connection(r.Context())
	if u := conn.LocalURL(); u != "" {
		out["local_url"] = u
	}
	if u := conn.RemoteURL(); u != "" {
		out["remote_url"] = u
	}
	// the phone offers Share list only when the owner turned shared lists on (SHARE-010)
	out["shares"] = conn.SharesEnabled && share.LinkBase(conn) != "" && a.CanEdit()
	writeJSON(w, 200, out)
	return nil
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request, _ identity.Actor) error {
	var in struct {
		Code       string `json:"code"`
		DeviceName string `json:"device_name"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	p, err := s.App.Identity.Pair(r.Context(), in.Code, in.DeviceName)
	if err != nil {
		return err
	}
	writeJSON(w, 201, p)
	return nil
}

// ---- home

func (s *Server) home(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	ctx := r.Context()
	counts, err := s.App.Catalog.Count(ctx, a)
	if err != nil {
		return err
	}
	recent, err := s.App.Catalog.Recent(ctx, a, 10)
	if err != nil {
		return err
	}
	due, err := s.App.Lending.DueNow(ctx, a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"counts": counts, "recent": recent, "due_soon": due.DueSoon, "overdue": due.Overdue, "overdue_count": due.OverdueCount})
	return nil
}
