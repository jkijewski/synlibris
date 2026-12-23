// Package httpapi is the REST adapter (api/openapi.yaml). It serves three
// listeners on 127.0.0.1: the app API (device tokens only, behind the
// dedicated app port), the web UI with the owner's API (session cookie), and
// the shared-list listener (ACC-090, NFR-050, SHARE-080; ADR 0003).
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/app"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Listener kinds.
const (
	KindApp   = "app"
	KindWeb   = "web"
	KindShare = "share"
)

// Server builds handlers for the listeners.
type Server struct {
	App    *app.App
	Log    *slog.Logger
	WebFS  fs.FS // built web UI; nil serves a placeholder
	routes []route
	// photoSlots bounds the photo requests in progress (NFR-060)
	photoSlots chan struct{}
}

type route struct {
	method, pattern string
	kinds           string // which listeners serve it: "app,web"
	auth            string // none, any, editor, owner
	h               handlerFunc
}

type handlerFunc func(w http.ResponseWriter, r *http.Request, a identity.Actor) error

type ctxKey int

const (
	actorKey      ctxKey = 1
	cookiePathKey ctxKey = 2
)

// cookiePath is the path the browser used to reach the web UI ("/" in
// development, "/synlibris/" behind DSM's alias).
func cookiePath(r *http.Request) string {
	if p, ok := r.Context().Value(cookiePathKey).(string); ok {
		return p
	}
	return "/"
}

// RouteInfo describes one API route (contract test).
type RouteInfo struct {
	Method, Pattern, Listeners, Auth string
}

// Routes lists every API route with the listeners that serve it.
func (s *Server) Routes() []RouteInfo {
	s.init()
	var out []RouteInfo
	for _, r := range s.routes {
		out = append(out, RouteInfo{r.method, r.pattern, r.kinds, r.auth})
	}
	return out
}

func (s *Server) init() {
	if s.routes != nil {
		return
	}
	s.photoSlots = make(chan struct{}, maxPhotoRequests)
	add := func(method, pattern, kinds, auth string, h handlerFunc) {
		s.routes = append(s.routes, route{method, pattern, kinds, auth, h})
	}
	both, web, appOnly := "app,web", "web", "app"
	add("GET", "/api/v1/version", both, "none", s.version)
	add("GET", "/api/v1/health", both, "none", s.health)
	add("POST", "/api/v1/auth/login", web, "none", s.login)
	add("POST", "/api/v1/auth/logout", web, "any", s.logout)
	add("GET", "/api/v1/auth/me", both, "any", s.me)
	add("POST", "/api/v1/auth/pair", appOnly, "none", s.pair)
	add("GET", "/api/v1/home", both, "any", s.home)

	add("GET", "/api/v1/items", both, "any", s.listItems)
	add("POST", "/api/v1/items", both, "editor", s.createItem)
	add("GET", "/api/v1/items/{id}", both, "any", s.getItem)
	add("PATCH", "/api/v1/items/{id}", both, "editor", s.patchItem)
	add("DELETE", "/api/v1/items/{id}", both, "editor", s.deleteItem)
	add("POST", "/api/v1/items/{id}/restore", both, "owner", s.restoreItem)
	add("POST", "/api/v1/items/{id}/copies", both, "editor", s.addCopy)
	add("PUT", "/api/v1/items/{id}/marks", both, "editor", s.putMarks)
	add("GET", "/api/v1/items/{id}/history", both, "editor", s.itemHistory)
	add("PUT", "/api/v1/items/{id}/cover", both, "editor", s.putCover)
	add("POST", "/api/v1/items/{id}/refresh", both, "editor", s.refreshItem)
	add("POST", "/api/v1/items/{id}/move", both, "editor", s.moveItem)
	add("PATCH", "/api/v1/copies/{id}", both, "editor", s.patchCopy)
	add("GET", "/api/v1/locations", both, "any", s.listLocations)
	add("POST", "/api/v1/locations", both, "editor", s.createLocation)
	add("PATCH", "/api/v1/locations/{id}", both, "editor", s.patchLocation)
	add("DELETE", "/api/v1/locations/{id}", both, "editor", s.deleteLocation)
	add("GET", "/api/v1/series", both, "any", s.listSeries)
	add("PATCH", "/api/v1/series", both, "editor", s.patchSeries)
	add("POST", "/api/v1/copies/{id}/remove", both, "editor", s.removeCopy)
	add("POST", "/api/v1/history/{seq}/undo", both, "editor", s.undo)
	add("GET", "/api/v1/activity", both, "editor", s.activity)
	add("GET", "/api/v1/covers/{id}", both, "any", s.cover)
	add("POST", "/api/v1/photos/straighten", both, "editor", s.straighten)

	add("GET", "/api/v1/lookup", both, "editor", s.lookupCode)
	add("GET", "/api/v1/lookup/search", both, "editor", s.lookupSearch)
	add("GET", "/api/v1/lookup/catno", both, "editor", s.lookupCatNo)
	add("GET", "/api/v1/media-types", both, "any", s.mediaTypes)
	add("POST", "/api/v1/check", both, "any", s.checkOwned)
	add("GET", "/api/v1/lookup/countries", web, "owner", s.lookupCountries)
	add("POST", "/api/v1/recognize", both, "editor", s.recognize)

	add("GET", "/api/v1/imports", web, "owner", s.listImports)
	add("POST", "/api/v1/imports", web, "owner", s.commitImport)
	add("POST", "/api/v1/imports/files", web, "owner", s.uploadImport)
	add("POST", "/api/v1/imports/preview", web, "owner", s.previewImport)
	add("POST", "/api/v1/imports/{id}/undo", web, "owner", s.importAction("undo"))
	add("POST", "/api/v1/imports/{id}/pause", web, "owner", s.importAction("pause"))
	add("POST", "/api/v1/imports/{id}/resume", web, "owner", s.importAction("resume"))
	add("POST", "/api/v1/imports/{id}/recheck", web, "owner", s.importAction("recheck"))
	add("GET", "/api/v1/imports/{id}/report", web, "owner", s.importReport)
	add("POST", "/api/v1/imports/{id}/report/{item}/accept", web, "owner", s.importAccept)
	add("GET", "/api/v1/admin/cover-fetch", web, "owner", s.coverFetchStatus)
	add("POST", "/api/v1/admin/cover-fetch", web, "owner", s.coverFetchStart)
	add("POST", "/api/v1/admin/cover-fetch/pause", web, "owner", s.coverFetchAction("pause"))
	add("POST", "/api/v1/admin/cover-fetch/resume", web, "owner", s.coverFetchAction("resume"))
	add("POST", "/api/v1/admin/cover-fetch/cancel", web, "owner", s.coverFetchAction("cancel"))
	add("GET", "/api/v1/admin/recheck", web, "owner", s.recheckStatus)
	add("POST", "/api/v1/admin/recheck", web, "owner", s.recheckStart)
	add("POST", "/api/v1/admin/recheck/pause", web, "owner", s.recheckAction("pause"))
	add("POST", "/api/v1/admin/recheck/resume", web, "owner", s.recheckAction("resume"))
	add("POST", "/api/v1/admin/recheck/cancel", web, "owner", s.recheckAction("cancel"))

	add("GET", "/api/v1/shares", both, "editor", s.listShares)
	add("POST", "/api/v1/shares", appOnly, "editor", s.createShare)
	add("DELETE", "/api/v1/shares/{id}", both, "editor", s.revokeShare)
	add("GET", "/api/v1/shares/defaults", appOnly, "editor", s.getShareDefaults)
	add("PUT", "/api/v1/shares/defaults", appOnly, "editor", s.putShareDefaults)

	add("GET", "/api/v1/friends", both, "editor", s.listFriends)
	add("POST", "/api/v1/friends", both, "editor", s.createFriend)
	add("GET", "/api/v1/friends/{id}", both, "editor", s.getFriend)
	add("PATCH", "/api/v1/friends/{id}", both, "editor", s.patchFriend)
	add("DELETE", "/api/v1/friends/{id}", both, "editor", s.deleteFriend)
	add("GET", "/api/v1/loans", both, "editor", s.listLoans)
	add("POST", "/api/v1/loans", both, "editor", s.createLoan)
	add("GET", "/api/v1/loans/due", both, "editor", s.dueLoans)
	add("GET", "/api/v1/loans/defaults", both, "editor", s.loanDefaults)
	add("GET", "/api/v1/loans/{id}", both, "editor", s.getLoan)
	add("PATCH", "/api/v1/loans/{id}", both, "editor", s.patchLoan)
	add("POST", "/api/v1/loans/{id}/return", both, "editor", s.returnLoan)
	add("POST", "/api/v1/loans/{id}/extend", both, "editor", s.extendLoan)
	add("POST", "/api/v1/loans/{id}/text", both, "editor", s.loanText)

	add("GET", "/api/v1/wishlist", both, "editor", s.listWishes)
	add("POST", "/api/v1/wishlist", both, "editor", s.addWish)
	add("GET", "/api/v1/wishlist/{id}", both, "editor", s.getWish)
	add("PATCH", "/api/v1/wishlist/{id}", both, "editor", s.patchWish)
	add("POST", "/api/v1/wishlist/{id}/close", both, "editor", s.closeWish)
	add("POST", "/api/v1/wishlist/{id}/restore", both, "editor", s.restoreWish)
	add("POST", "/api/v1/wishlist/{id}/to-library", both, "editor", s.wishToLibrary)
	add("GET", "/api/v1/wishlist/{id}/cover", both, "editor", s.wishCover)

	add("GET", "/api/v1/sources", both, "any", s.listSources)
	add("PUT", "/api/v1/sources/order", web, "owner", s.putSourceOrder)
	add("PATCH", "/api/v1/sources/{id}", web, "owner", s.patchSource)
	add("PUT", "/api/v1/sources/{id}/credential", web, "owner", s.putCredential)
	add("POST", "/api/v1/sources/{id}/test", web, "owner", s.testSource)
	add("GET", "/api/v1/backups", web, "owner", s.listBackups)
	add("POST", "/api/v1/backups", web, "owner", s.makeBackup)
	add("POST", "/api/v1/export", web, "owner", s.exportFile)
	add("POST", "/api/v1/export/import", web, "owner", s.importExport)
	add("POST", "/api/v1/library/clear", web, "owner", s.clearLibrary)
	add("GET", "/api/v1/reports/{name}", web, "owner", s.report)
	add("GET", "/api/v1/debug/photos", web, "owner", s.listDebugPhotos)
	add("GET", "/api/v1/debug/photos/{id}", web, "owner", s.debugPhoto)
	add("DELETE", "/api/v1/debug/photos", web, "owner", s.clearDebugPhotos)
	add("GET", "/api/v1/settings/{section}", web, "owner", s.getSettings)
	add("PUT", "/api/v1/settings/{section}", web, "owner", s.putSettings)
	add("POST", "/api/v1/settings/connection/detect-fingerprint", web, "owner", s.detectFingerprint)

	add("GET", "/api/v1/users", web, "owner", s.listUsers)
	add("POST", "/api/v1/users", web, "owner", s.createUser)
	add("PATCH", "/api/v1/users/{id}", web, "owner", s.patchUser)
	add("DELETE", "/api/v1/users/{id}", web, "owner", s.deleteUser)
	add("POST", "/api/v1/users/{id}/pairing-codes", web, "owner", s.pairingCode)
	add("DELETE", "/api/v1/users/{id}/devices", web, "owner", s.unpairAll)
	add("GET", "/api/v1/devices", web, "owner", s.listDevices)
	add("DELETE", "/api/v1/devices/self", appOnly, "any", s.unpairSelf)
	add("DELETE", "/api/v1/devices/{id}", web, "owner", s.unpairDevice)
}

// Handler returns the handler of one listener.
func (s *Server) Handler(kind string) http.Handler {
	s.init()
	mux := http.NewServeMux()
	if kind != KindShare {
		for _, rt := range s.routes {
			if !strings.Contains(rt.kinds, kind) {
				continue
			}
			mux.Handle(rt.method+" "+rt.pattern, s.wrap(kind, rt))
		}
		mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
			writeErr(w, &platform.Error{Kind: platform.ErrNotFound, Code: "not_found", Message: "No such endpoint."})
		})
	}
	if kind == KindWeb {
		mux.Handle("/", s.webUI())
		return s.common(kind, lanOnly(mux))
	}
	if kind == KindShare {
		return s.common(kind, s.shareHandler())
	}
	// The app port serves nothing else: no web UI, no login (ACC-090).
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	return s.common(kind, mux)
}

// common adds security headers, limits and panic recovery.
func (s *Server) common(kind string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if kind == KindWeb {
			h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		} else {
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		}
		if kind == KindWeb {
			// DSM's /synlibris alias may forward its prefix
			if rest, ok := strings.CutPrefix(r.URL.Path, "/synlibris"); ok && (rest == "" || rest[0] == '/') {
				r.URL.Path = "/" + strings.TrimPrefix(rest, "/")
				r.URL.RawPath = ""
				// the browser sees /synlibris/…: scope the session cookie to it,
				// so other apps on the same DSM host never receive it
				r = r.WithContext(context.WithValue(r.Context(), cookiePathKey, "/synlibris/"))
			}
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		defer func() {
			if p := recover(); p != nil {
				s.Log.Error("panic", "path", r.URL.Path, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				writeErr(sw, errors.New("internal"))
			}
			// path only: queries can hold search words, never secrets, but keep logs small
			s.Log.Debug("request", "listener", kind, "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(sw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

const sessionCookie = "synlibris_session"

// httpSessionCookie holds sessions signed in over plain HTTP at home
// (WEB-010). It has its own name because browsers refuse to let an HTTP page
// replace a Secure cookie of the same name and path (left by an earlier
// HTTPS sign-in): the new session would be dropped silently.
const httpSessionCookie = "synlibris_session_http"

// sessionCookies lists the session cookies a request carries, the HTTPS one
// first.
func sessionCookies(r *http.Request) []string {
	var out []string
	for _, n := range []string{sessionCookie, httpSessionCookie} {
		if c, err := r.Cookie(n); err == nil && c.Value != "" {
			out = append(out, c.Value)
		}
	}
	return out
}

// webSession returns the actor and CSRF token of the first valid session
// cookie of the request.
func (s *Server) webSession(ctx context.Context, r *http.Request) (identity.Actor, string, bool) {
	for _, tok := range sessionCookies(r) {
		if act, csrf, err := s.App.Identity.SessionActor(ctx, tok); err == nil {
			return act, csrf, true
		}
	}
	return identity.Actor{}, "", false
}

func (s *Server) wrap(kind string, rt route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var a identity.Actor
		authed := false
		switch kind {
		case KindApp:
			if tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && tok != "" {
				act, err := s.App.Identity.DeviceActor(ctx, tok)
				if err != nil && rt.auth != "none" {
					writeErr(w, err)
					return
				}
				a, authed = act, err == nil
			}
		case KindWeb:
			if act, csrf, ok := s.webSession(ctx, r); ok {
				if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(csrf)) != 1 {
					writeErr(w, &platform.Error{Kind: platform.ErrForbidden, Code: "csrf", Message: "Reload the page and try again."})
					return
				}
				a, authed = act, true
			}
		}
		switch rt.auth {
		case "any", "editor", "owner":
			if !authed {
				writeErr(w, &platform.Error{Kind: platform.ErrUnauthorized, Code: "unauthorized", Message: "Please sign in or pair this phone."})
				return
			}
		}
		if (rt.auth == "editor" && !a.CanEdit()) || (rt.auth == "owner" && !a.IsOwner()) {
			writeErr(w, platform.Forbidden("You are not allowed to do this."))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, bodyLimit(r))
		if err := rt.h(w, r.WithContext(context.WithValue(ctx, actorKey, a)), a); err != nil {
			s.logErr(r, err)
			writeErr(w, err)
		}
	})
}

func bodyLimit(r *http.Request) int64 {
	if strings.HasSuffix(r.URL.Path, "/imports/files") {
		return 51 << 20 // import files up to 50 MB (IMP-020)
	}
	if strings.HasSuffix(r.URL.Path, "/export/import") {
		return 201 << 20 // a SynLibris export up to 200 MB (EXP-120)
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") || strings.HasPrefix(r.Header.Get("Content-Type"), "image/") {
		return 16 << 20 // photos up to 15 MB (NFR-060)
	}
	return 1 << 20
}

func (s *Server) logErr(r *http.Request, err error) {
	var pe *platform.Error
	if errors.As(err, &pe) || errors.Is(err, platform.ErrPrecondition) {
		return
	}
	s.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err.Error())
}

// ---- helpers

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func writeErr(w http.ResponseWriter, err error) {
	status, body := 500, apiError{Code: "internal", Message: "Something went wrong on the NAS."}
	var pe *platform.Error
	var pre *catalog.PreconditionError
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &pre):
		status = http.StatusPreconditionFailed
		body = apiError{Code: "changed", Message: "Changed by " + pre.ChangedBy + " a moment ago.", Details: map[string]any{"changed_by": pre.ChangedBy, "changed_at": pre.ChangedAt, "version": pre.Version}}
	case errors.As(err, &mbe):
		status, body = http.StatusRequestEntityTooLarge, apiError{Code: "too_large", Message: "The upload is too large."}
	case errors.As(err, &pe):
		body = apiError{Code: pe.Code, Message: pe.Message, Details: pe.Details}
		switch {
		case errors.Is(pe, platform.ErrNotFound):
			status = 404
		case errors.Is(pe, platform.ErrForbidden):
			status = 403
		case errors.Is(pe, platform.ErrUnauthorized):
			status = 401
		case errors.Is(pe, platform.ErrInvalid):
			status = 400
		case errors.Is(pe, platform.ErrLocked):
			status = 429
		case errors.Is(pe, platform.ErrConflict):
			status = 409
		}
	case errors.Is(err, platform.ErrUnauthorized):
		status, body = 401, apiError{Code: "unauthorized", Message: "Please sign in or pair this phone."}
	}
	writeJSON(w, status, body)
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return err
		}
		return platform.Invalid("bad_json", "The request could not be read: "+err.Error())
	}
	return nil
}

func readBody(r *http.Request) ([]byte, error) { return io.ReadAll(r.Body) }

func pathID(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if !platform.ValidID(id) {
		return "", platform.NotFound("No such record.")
	}
	return id, nil
}

func qInt(r *http.Request, k string) int {
	n, _ := strconv.Atoi(r.URL.Query().Get(k))
	return n
}

func etag(v int) string { return `"v` + strconv.Itoa(v) + `"` }

// ifMatch parses If-Match: "v3" → 3; * → 0 (overwrite). Missing → error (NFR-120).
func ifMatch(r *http.Request) (int, error) {
	h := strings.TrimSpace(r.Header.Get("If-Match"))
	if h == "*" {
		return 0, nil
	}
	h = strings.TrimPrefix(h, "W/")
	if n, err := strconv.Atoi(strings.TrimPrefix(strings.Trim(h, `"`), "v")); err == nil && n > 0 {
		return n, nil
	}
	return 0, &platform.Error{Kind: platform.ErrInvalid, Code: "if_match_required", Message: "Send If-Match with the item's ETag."}
}
