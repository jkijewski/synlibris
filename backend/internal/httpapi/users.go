package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/qr"
	"github.com/jkijewski/synlibris/backend/internal/settings"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	us, err := s.App.Identity.ListUsers(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"users": us})
	return nil
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in identity.UserInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	u, err := s.App.Identity.CreateUser(r.Context(), in)
	if err != nil {
		return err
	}
	writeJSON(w, 201, u)
	return nil
}

func (s *Server) patchUser(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in identity.UserInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.Role != nil {
		return platform.Invalid("role_readonly", "The role of an account cannot be changed.")
	}
	if err := s.App.Identity.UpdateUser(r.Context(), id, in); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.App.Identity.RemoveUser(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

// PairingPayload is the content of the pairing QR code (ACC-050): address and
// ports, the certificate fingerprint and the one-time code; no password and no
// long-lived token.
type PairingPayload struct {
	V           int    `json:"v"`
	URL         string `json:"url"`                  // local address and port (home network)
	RemoteURL   string `json:"remote_url,omitempty"` // used only when the local one cannot be reached
	SharePort   int    `json:"share_port"`
	Fingerprint string `json:"fp"`
	Code        string `json:"code"`
}

func (s *Server) pairingCode(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	conn := s.App.Settings.Connection(r.Context())
	if conn.LocalAddress == "" {
		return platform.Invalid("no_address", "Set the local address and port in Settings → Connection first.")
	}
	if conn.CertFingerprint == "" {
		return platform.Invalid("no_fingerprint", "Set or detect the certificate fingerprint in Settings → Connection first.")
	}
	code, exp, err := s.App.Identity.CreatePairingCode(r.Context(), id)
	if err != nil {
		return err
	}
	p := PairingPayload{V: 2, URL: conn.LocalURL(), RemoteURL: conn.RemoteURL(), SharePort: conn.SharePort, Fingerprint: conn.CertFingerprint, Code: code}
	text, _ := json.Marshal(p)
	png, err := qr.PNG("synlibris:"+base64.RawURLEncoding.EncodeToString(text), 360)
	if err != nil {
		return err
	}
	writeJSON(w, 201, map[string]any{"expires_at": exp.UTC().Format(time.RFC3339), "payload": p,
		"qr_png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)})
	return nil
}

func (s *Server) unpairAll(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	n, err := s.App.Identity.UnpairAll(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]int64{"unpaired": n})
	return nil
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	ds, err := s.App.Identity.ListDevices(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"devices": ds})
	return nil
}

func (s *Server) unpairDevice(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.App.Identity.Unpair(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) unpairSelf(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	if a.DeviceID == "" {
		return platform.Invalid("not_a_phone", "Only a paired phone can unpair itself.")
	}
	if err := s.App.Identity.Unpair(r.Context(), a.DeviceID); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

// silence unused imports in some build tags
var _ settings.Connection
