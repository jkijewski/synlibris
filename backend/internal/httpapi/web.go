package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const placeholder = `<!doctype html><html lang="en"><meta charset="utf-8"><title>SynLibris</title>
<body><h1>SynLibris</h1><p>The web UI was not built into this binary. Run <code>make web</code> and rebuild.</p></body></html>`

// webUI serves the embedded single-page app; unknown paths get index.html
// so client-side routes work (WEB-010).
func (s *Server) webUI() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if s.WebFS == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(placeholder))
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(s.WebFS, p); err != nil {
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFileFS(w, r, s.WebFS, p)
	})
}
