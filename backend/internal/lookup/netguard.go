package lookup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrNotAllowed is returned for a host outside the allow-list or a private address.
var ErrNotAllowed = errors.New("outbound connection not allowed")

// Guard enforces the outbound allow-list: only hosts of enabled sources, and
// only public addresses (LKP-110, NFR-030). Offline mode refuses everything.
type Guard struct {
	mu      sync.RWMutex
	hosts   map[string]bool
	offline bool
	Log     *slog.Logger
}

// SetHosts replaces the allowed host names.
func (g *Guard) SetHosts(hosts []string, offline bool) {
	m := map[string]bool{}
	for _, h := range hosts {
		m[strings.ToLower(h)] = true
	}
	g.mu.Lock()
	g.hosts, g.offline = m, offline
	g.mu.Unlock()
}

// Allowed reports whether host may be contacted.
func (g *Guard) Allowed(host string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.offline {
		return false
	}
	host = strings.ToLower(host)
	if strings.Contains(host, "*") {
		return false
	}
	if g.hosts[host] {
		return true
	}
	// "*.us.archive.org" allows one level of numbered mirrors (Open Library
	// cover images are served from ia800100.us.archive.org and the like).
	if i := strings.IndexByte(host, '.'); i > 0 {
		return g.hosts["*"+host[i:]]
	}
	return false
}

func publicIP(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() ||
		ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() || ip.Equal(net.IPv4bcast) ||
		// carrier-grade NAT 100.64.0.0/10
		ip.To4() != nil && ip.To4()[0] == 100 && ip.To4()[1]&0xc0 == 64)
}

// Client returns an HTTP client that refuses everything not allowed. It sends no
// cookies and follows at most 3 redirects, each checked again.
func (g *Guard) Client(userAgent string) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{
		Proxy: nil, // never through an environment proxy: the NAS talks to sources directly
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if !g.Allowed(host) {
				g.refused(host)
				return nil, fmt.Errorf("%w: %s", ErrNotAllowed, host)
			}
			ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if !publicIP(ip) {
					g.refused(host + " (" + ip.String() + ")")
					return nil, fmt.Errorf("%w: %s resolves to a private address", ErrNotAllowed, host)
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{
		Transport: &uaTransport{tr, userAgent},
		Timeout:   10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" || !g.Allowed(req.URL.Hostname()) {
				g.refused(req.URL.Hostname())
				return fmt.Errorf("%w: redirect to %s", ErrNotAllowed, req.URL.Hostname())
			}
			return nil
		},
	}
}

func (g *Guard) refused(host string) {
	if g.Log != nil {
		g.Log.Warn("outbound connection refused", "host", host)
	}
}

type uaTransport struct {
	base http.RoundTripper
	ua   string
}

func (t *uaTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", t.ua)
	r.Header.Del("Cookie")
	return t.base.RoundTrip(r)
}
