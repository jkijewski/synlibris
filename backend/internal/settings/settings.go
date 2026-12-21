// Package settings stores the owner's settings by section (WEB-050).
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Connection is Settings → Connection (ACC-090, APP-015, SHARE-080). Phones use
// the local address on the home network and the remote one only when the local
// one cannot be reached.
type Connection struct {
	LocalAddress    string `json:"local_address"`  // home network, e.g. https://192.168.1.10 (no port)
	LocalPort       int    `json:"local_port"`     // dedicated HTTPS port of the DSM reverse-proxy rule for the app
	RemoteAddress   string `json:"remote_address"` // away from home, e.g. https://library.example.com; optional
	RemotePort      int    `json:"remote_port"`    // the router's forwarded port; optional
	SharePort       int    `json:"share_port"`     // dedicated HTTPS port for shared lists
	SharesEnabled   bool   `json:"shares_enabled"`
	CertFingerprint string `json:"cert_fingerprint"` // SHA-256 of the certificate on the app port, hex with colons
	// WebPlainHTTP lets the owner use the web UI over plain HTTP at home
	// (http://<nas>/synlibris/), with no certificate warning, the way DSM
	// itself is used on port 5000 (WEB-010). Off by default: the web UI then
	// switches to HTTPS. The web UI answers only the home network either way.
	WebPlainHTTP bool `json:"web_plain_http"`
}

// LocalURL is the address phones use at home ("" when not set).
func (c Connection) LocalURL() string {
	if c.LocalAddress == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", c.LocalAddress, c.LocalPort)
}

// RemoteURL is the address phones use away from home ("" when not set).
func (c Connection) RemoteURL() string {
	if c.RemoteAddress == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", c.RemoteAddress, c.RemotePort)
}

// Region is Settings → Region.
type Region struct {
	Currency string `json:"currency"` // ISO 4217 code for value fields; "" = not set
	// HomeCountry is "Most of my collection comes from" (LKP-020): a code from
	// the routing table's countries, or "" for automatic (by ISBN group).
	HomeCountry string `json:"home_country"`
}

// Offline is Settings → Offline mode (NFR-040).
type Offline struct {
	Enabled bool `json:"enabled"`
}

// Wishlist is the family-wide switch (WISH-040), used from M4.
type Wishlist struct {
	OnAdd string `json:"on_add"` // remove, ask, keep
}

// Lending is Settings → Lending (LEND-030, LEND-080), one for the whole
// family: the return period chosen when lending unless the person picks
// another, and how many days before the return date a loan is "due soon".
type Lending struct {
	DefaultPeriod string `json:"default_period"` // 2w, 1m, 3m
	DueSoonDays   int    `json:"due_soon_days"`
}

// Debug is Settings → Debug mode (NFR-200): timings in the apps and a copy of
// each recognised photo on the NAS. Off by default; for test builds only.
type Debug struct {
	Enabled bool `json:"enabled"`
}

// Backup is Settings → Backups (EXP-070): the daily time (NAS local time,
// HH:MM) at which the consistent copy for Hyper Backup is refreshed. Set it
// shortly before the Hyper Backup task runs.
type Backup struct {
	CopyTime string `json:"copy_time"`
}

// Store reads and writes sections. Countries lists the valid home_country
// codes (from the lookup routing table); nil accepts none but "".
type Store struct {
	DB        *storage.DB
	Countries []string
	// DebugAllowed is true only in test builds (NFR-200): release builds
	// have no debug section, so debug mode cannot be switched on.
	DebugAllowed bool
}

// Defaults per section.
func defaults(section string) (any, bool) {
	switch section {
	case "connection":
		return &Connection{LocalPort: 9443, RemotePort: 9443, SharePort: 8443}, true
	case "region":
		return &Region{Currency: DefaultCurrency}, true
	case "offline":
		return &Offline{}, true
	case "wishlist":
		return &Wishlist{OnAdd: "remove"}, true
	case "debug":
		return &Debug{}, true
	case "lending":
		return &Lending{DefaultPeriod: "1m", DueSoonDays: 3}, true
	case "backup":
		return &Backup{CopyTime: "02:30"}, true
	}
	return nil, false
}

// Sections lists the known section names.
var Sections = []string{"connection", "region", "offline", "wishlist", "debug", "backup", "lending"}

// Get returns a section (with defaults filled in).
func (s *Store) Get(ctx context.Context, section string) (any, error) {
	v, ok := defaults(section)
	if !ok || section == "debug" && !s.DebugAllowed {
		return nil, platform.NotFound("No such settings section.")
	}
	var raw string
	err := s.DB.R.QueryRowContext(ctx, `SELECT json FROM platform_settings WHERE section=?`, section).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), v)
		switch c := v.(type) {
		case *Connection:
			upgradeConnection(c, raw)
		case *Region:
			upgradeRegion(c, raw)
		}
	}
	return v, nil
}

// upgradeConnection reads settings saved by 0.1.0-1, which had a single app
// address: it becomes the remote address.
func upgradeConnection(c *Connection, raw string) {
	var old struct {
		AppAddress string `json:"app_address"`
		AppPort    int    `json:"app_port"`
	}
	if json.Unmarshal([]byte(raw), &old) == nil && old.AppAddress != "" && c.RemoteAddress == "" && c.LocalAddress == "" {
		c.RemoteAddress = old.AppAddress
		if old.AppPort != 0 {
			c.RemotePort = old.AppPort
		}
	}
}

// upgradeRegion reads settings saved by 0.1.0, whose only choice was "my
// books are mostly Polish".
func upgradeRegion(c *Region, raw string) {
	var old struct {
		PolishFirst *bool `json:"polish_first"`
	}
	if json.Unmarshal([]byte(raw), &old) == nil && old.PolishFirst != nil && *old.PolishFirst && c.HomeCountry == "" {
		c.HomeCountry = "PL"
	}
}

// cleanAddress accepts "host" or "https://host" and returns "https://host".
func cleanAddress(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return "", nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Port() != "" || (u.Path != "" && u.Path != "/") || u.User != nil {
		return "", platform.Invalid("bad_address", "Enter the address as a name or IP address (https:// optional), without a port or path.")
	}
	return "https://" + u.Host, nil
}

var reCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

var reFingerprint = regexp.MustCompile(`^([0-9A-F]{2}:){31}[0-9A-F]{2}$`)

// Put validates and stores a section.
func (s *Store) Put(ctx context.Context, section string, body []byte) (any, error) {
	v, ok := defaults(section)
	if !ok || section == "debug" && !s.DebugAllowed {
		return nil, platform.NotFound("No such settings section.")
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return nil, platform.Invalid("bad_settings", "The settings could not be read: "+err.Error())
	}
	switch c := v.(type) {
	case *Connection:
		var err error
		if c.LocalAddress, err = cleanAddress(c.LocalAddress); err != nil {
			return nil, err
		}
		if c.RemoteAddress, err = cleanAddress(c.RemoteAddress); err != nil {
			return nil, err
		}
		if c.RemoteAddress != "" && c.LocalAddress == "" {
			return nil, platform.Invalid("no_local_address", "Set the local (home network) address too: phones use the remote one only away from home.")
		}
		for _, p := range []int{c.LocalPort, c.RemotePort, c.SharePort} {
			if p < 1 || p > 65535 {
				return nil, platform.Invalid("bad_port", "Ports are 1–65535.")
			}
		}
		if c.LocalPort == c.SharePort || c.RemotePort == c.SharePort {
			return nil, platform.Invalid("bad_port", "The app ports and the shared-list port must differ.")
		}
		if c.LocalPort == 5000 || c.LocalPort == 5001 || c.RemotePort == 5000 || c.RemotePort == 5001 || c.SharePort == 5000 || c.SharePort == 5001 {
			return nil, platform.Invalid("dsm_port", "The app and shared-list ports must be dedicated to SynLibris, not DSM's own ports.")
		}
		c.CertFingerprint = strings.ToUpper(strings.TrimSpace(c.CertFingerprint))
		if c.CertFingerprint != "" && !reFingerprint.MatchString(c.CertFingerprint) {
			return nil, platform.Invalid("bad_fingerprint", "The fingerprint is 32 hex pairs separated by colons.")
		}
	case *Region:
		c.Currency = strings.ToUpper(strings.TrimSpace(c.Currency))
		if c.Currency != "" && !reCurrency.MatchString(c.Currency) {
			return nil, platform.Invalid("bad_currency", "Use a three-letter currency code, for example EUR, USD or PLN.")
		}
		c.HomeCountry = strings.ToUpper(strings.TrimSpace(c.HomeCountry))
		if c.HomeCountry != "" && !slices.Contains(s.Countries, c.HomeCountry) {
			return nil, platform.Invalid("bad_country", "Choose a country from the list, or Automatic.")
		}
	case *Backup:
		c.CopyTime = strings.TrimSpace(c.CopyTime)
		if _, _, ok := ParseClock(c.CopyTime); !ok {
			return nil, platform.Invalid("bad_time", "Enter the time as HH:MM, for example 09:30.")
		}
	case *Lending:
		if !slices.Contains([]string{"2w", "1m", "3m"}, c.DefaultPeriod) {
			return nil, platform.Invalid("bad_period", "Choose 2 weeks, 1 month or 3 months.")
		}
		if c.DueSoonDays < 0 || c.DueSoonDays > 30 {
			return nil, platform.Invalid("bad_days", "\"Due soon\" starts 0 to 30 days before the return date.")
		}
	case *Wishlist:
		if c.OnAdd != "remove" && c.OnAdd != "ask" && c.OnAdd != "keep" {
			return nil, platform.Invalid("bad_choice", "Choose remove, ask or keep.")
		}
	}
	b, _ := json.Marshal(v)
	_, err := s.DB.W.ExecContext(ctx, `INSERT OR REPLACE INTO platform_settings VALUES (?, ?)`, section, string(b))
	return v, err
}

// Lending returns the lending section.
func (s *Store) Lending(ctx context.Context) Lending {
	v, err := s.Get(ctx, "lending")
	if err != nil {
		return Lending{DefaultPeriod: "1m", DueSoonDays: 3}
	}
	return *v.(*Lending)
}

// Connection returns the connection section.
func (s *Store) Connection(ctx context.Context) Connection {
	v, _ := s.Get(ctx, "connection")
	return *v.(*Connection)
}

// HomeCountry returns "Most of my collection comes from" ("" = automatic).
func (s *Store) HomeCountry(ctx context.Context) string {
	v, _ := s.Get(ctx, "region")
	return v.(*Region).HomeCountry
}

// DefaultCurrency is the library currency until the owner picks another
// (CAT-120: PLN by default, any ISO 4217 code).
const DefaultCurrency = "PLN"

// Currency returns the currency of copy values (no conversion).
func (s *Store) Currency(ctx context.Context) string {
	v, _ := s.Get(ctx, "region")
	if c := v.(*Region).Currency; c != "" {
		return c
	}
	return DefaultCurrency
}

// WebPlainHTTP reports whether the web UI may be used over plain HTTP at
// home (WEB-010).
func (s *Store) WebPlainHTTP(ctx context.Context) bool {
	return s.Connection(ctx).WebPlainHTTP
}

// OfflineMode returns the offline switch.
func (s *Store) OfflineMode(ctx context.Context) bool {
	v, _ := s.Get(ctx, "offline")
	return v.(*Offline).Enabled
}

// DebugMode returns the debug switch (NFR-200).
func (s *Store) DebugMode(ctx context.Context) bool {
	if !s.DebugAllowed {
		return false
	}
	v, _ := s.Get(ctx, "debug")
	return v.(*Debug).Enabled
}

// BackupCopyTime returns the daily copy time (hour, minute), EXP-070.
func (s *Store) BackupCopyTime(ctx context.Context) (int, int) {
	v, _ := s.Get(ctx, "backup")
	h, m, ok := ParseClock(v.(*Backup).CopyTime)
	if !ok {
		return 2, 30
	}
	return h, m
}

var reClock = regexp.MustCompile(`^([01]?[0-9]|2[0-3]):([0-5][0-9])$`)

// ParseClock reads "HH:MM" (24-hour).
func ParseClock(s string) (int, int, bool) {
	m := reClock.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	var h, mi int
	fmt.Sscanf(m[1], "%d", &h)
	fmt.Sscanf(m[2], "%d", &mi)
	return h, mi, true
}
