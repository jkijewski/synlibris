package httpapi

import (
	"embed"
	"encoding/base64"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/qr"
	"github.com/jkijewski/synlibris/backend/internal/share"
)

// ---- API for the apps (SHARE-010..040)

func (s *Server) listShares(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	l, err := s.App.Shares.List(r.Context(), a)
	if err != nil {
		return err
	}
	conn := s.App.Settings.Connection(r.Context())
	writeJSON(w, 200, map[string]any{"shares": l, "enabled": conn.SharesEnabled && share.LinkBase(conn) != ""})
	return nil
}

func (s *Server) createShare(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in share.CreateInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	c, err := s.App.Shares.Create(r.Context(), a, in)
	if err != nil {
		return err
	}
	// the phone gets the link only as a picture to show full screen (SHARE-040)
	png, err := qr.PNG(c.QRText, 480)
	if err != nil {
		return err
	}
	out := map[string]any{"share": c.Info, "qr_png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}
	if c.Link != "" {
		out["link"] = c.Link // wishlists: the Copy link button (SHARE-045)
	}
	writeJSON(w, 201, out)
	return nil
}

func (s *Server) revokeShare(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.App.Shares.Revoke(r.Context(), a, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) getShareDefaults(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	o, err := s.App.Shares.Defaults(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, o)
	return nil
}

func (s *Server) putShareDefaults(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var o share.Options
	if err := readJSON(r, &o); err != nil {
		return err
	}
	o, err := s.App.Shares.PutDefaults(r.Context(), a, o)
	if err != nil {
		return err
	}
	writeJSON(w, 200, o)
	return nil
}

// ---- the share listener (SHARE-060..100)

//go:embed sharepage
var sharePage embed.FS

// notAvailable is the one answer for a wrong, expired or revoked token, and
// for every request while no share is valid (SHARE-080, SHARE-100).
const notAvailable = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex"><title>Shared list</title></head>
<body style="font-family:system-ui,sans-serif;margin:3rem 1.5rem;color:#222"><h1 style="font-size:1.4rem">This list is no longer available</h1>
<p>Ask the person who shared it for a new code.</p></body></html>`

const shareCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func writeNotAvailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(notAvailable))
}

// shareHandler knows only /s/… routes; the API, web UI and login are not
// reachable through it (SHARE-080).
func (s *Server) shareHandler() http.Handler {
	lim := &ipLimiter{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("Content-Security-Policy", shareCSP)
		ip := "?"
		if c := clientIP(r); c != nil {
			ip = c.String()
		}
		if !lim.allow(ip, time.Now()) {
			h.Set("Retry-After", "60")
			http.Error(w, "Too many requests. Try again in a minute.", http.StatusTooManyRequests)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeNotAvailable(w)
			return
		}
		ctx := r.Context()
		if !s.App.Shares.AnyValid(ctx) {
			writeNotAvailable(w)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, "/s/")
		if !ok {
			writeNotAvailable(w)
			return
		}
		if asset, ok := strings.CutPrefix(rest, "assets/"); ok {
			serveShareAsset(w, asset)
			return
		}
		tok, sub, _ := strings.Cut(rest, "/")
		l, ok := s.App.Shares.Resolve(ctx, tok)
		if !ok {
			lim.miss(ip, time.Now())
			writeNotAvailable(w)
			return
		}
		switch {
		case sub == "":
			s.App.Shares.Opened(ctx, l.ID)
			b, _ := sharePage.ReadFile("sharepage/index.html")
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(b)
		case sub == "list.json":
			list, err := s.App.Shares.Build(ctx, l)
			if err != nil {
				s.Log.Error("share list", "err", err.Error())
				http.Error(w, "The list could not be made.", http.StatusInternalServerError)
				return
			}
			writeJSON(w, 200, list)
		case strings.HasPrefix(sub, "c/") && strings.HasSuffix(sub, ".jpg"):
			n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(sub, "c/"), ".jpg"))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			rel, ok := s.App.Shares.CoverAt(ctx, l, n)
			if !ok {
				http.NotFound(w, r)
				return
			}
			p, err := s.App.Media.Path(rel, true)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			f, err := os.Open(p)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			fi, _ := f.Stat()
			h.Set("Content-Type", "image/jpeg")
			h.Set("Cache-Control", "private, max-age=600")
			http.ServeContent(w, r, "", fi.ModTime(), f)
		default:
			writeNotAvailable(w)
		}
	})
}

func serveShareAsset(w http.ResponseWriter, name string) {
	types := map[string]string{"share.js": "text/javascript; charset=utf-8", "share.css": "text/css; charset=utf-8"}
	ct, ok := types[name]
	if !ok {
		writeNotAvailable(w)
		return
	}
	b, err := sharePage.ReadFile("sharepage/" + name)
	if err != nil {
		writeNotAvailable(w)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(b)
}

// ipLimiter is the per-IP rate limit of the share port (SHARE-100): at most
// 300 requests a minute (a page, its list and the covers as they scroll in),
// and after 10 wrong tokens in 10 minutes the address gets nothing for the
// rest of that time. Counters live only in memory and are dropped as they age.
type ipLimiter struct {
	mu  sync.Mutex
	req map[string]*window
	bad map[string]*window
}

type window struct {
	start time.Time
	n     int
}

const (
	shareReqPerMin  = 300
	shareMissLimit  = 10
	shareMissWindow = 10 * time.Minute
)

func bump(m map[string]*window, key string, now time.Time, span time.Duration) *window {
	w := m[key]
	if w == nil || now.Sub(w.start) >= span {
		w = &window{start: now}
		m[key] = w
	}
	return w
}

func (l *ipLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.req == nil {
		l.req, l.bad = map[string]*window{}, map[string]*window{}
	}
	if len(l.req) > 10000 { // forget old windows now and then
		for k, w := range l.req {
			if now.Sub(w.start) >= time.Minute {
				delete(l.req, k)
			}
		}
		for k, w := range l.bad {
			if now.Sub(w.start) >= shareMissWindow {
				delete(l.bad, k)
			}
		}
	}
	if b := l.bad[ip]; b != nil && now.Sub(b.start) < shareMissWindow && b.n >= shareMissLimit {
		return false
	}
	w := bump(l.req, ip, now, time.Minute)
	w.n++
	return w.n <= shareReqPerMin
}

func (l *ipLimiter) miss(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	bump(l.bad, ip, now, shareMissWindow).n++
}
