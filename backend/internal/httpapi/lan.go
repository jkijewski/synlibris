package httpapi

import (
	"net"
	"net/http"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

var errLAN = platform.Error{Kind: platform.ErrForbidden, Code: "home_network_only", Message: "The SynLibris web UI is available only on your home network."}

// The owner's web UI and API answer only the home network (WEB-010): DSM's /synlibris alias is on port 443, which routers
// often forward, and the owner never needs the web UI away from home.

const lanOnlyPage = `<!doctype html><html lang="en"><meta charset="utf-8"><title>SynLibris</title>
<body style="font-family:sans-serif;margin:3rem"><h1>SynLibris</h1>
<p>The SynLibris web UI is available only on your home network.</p></body></html>`

// clientIP returns the address of the browser. Behind DSM the request comes
// from nginx on the loopback address and the browser's address is in
// X-Real-IP (set by DSM from the connection) or as the last entry of
// X-Forwarded-For (appended by DSM). With no forwarding header, the request
// came straight to the loopback listener (the NAS itself or development).
func clientIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer == nil || !peer.IsLoopback() {
		return peer // not through the local reverse proxy: the peer itself
	}
	var real, fwd net.IP
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
		if real = net.ParseIP(v); real == nil {
			return nil
		}
	}
	if v := r.Header.Values("X-Forwarded-For"); len(v) > 0 {
		parts := strings.Split(v[len(v)-1], ",")
		if fwd = net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); fwd == nil {
			return nil
		}
	}
	switch {
	case real != nil && fwd != nil && !real.Equal(fwd):
		return nil // headers disagree: someone sent their own, refuse
	case real != nil:
		return real
	case fwd != nil:
		return fwd
	case r.Header.Get("Forwarded") != "":
		return nil // a proxy we do not know
	}
	return peer
}

// homeNetwork reports whether ip is a loopback, private (RFC 1918, IPv6 ULA)
// or link-local address.
func homeNetwork(ip net.IP) bool {
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// lanOnly refuses requests from outside the home network with 403.
func lanOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if homeNetwork(clientIP(r)) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, &errLAN)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(lanOnlyPage))
	})
}
