package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/app"
	"github.com/jkijewski/synlibris/backend/internal/diag"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// errNoDebug: release builds have no debug mode (NFR-200).
var errNoDebug = platform.NotFound("Debug mode exists only in test builds.")

func (s *Server) listDebugPhotos(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	if !s.App.Settings.DebugAllowed {
		return errNoDebug
	}
	writeJSON(w, 200, map[string]any{"enabled": s.App.Settings.DebugMode(r.Context()), "records": s.App.Diag.List(100)})
	return nil
}

func (s *Server) debugPhoto(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	if !s.App.Settings.DebugAllowed {
		return errNoDebug
	}
	b, err := s.App.Diag.Photo(r.PathValue("id"))
	if errors.Is(err, diag.ErrNotFound) {
		return platform.NotFound("No such debug photo.")
	} else if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(b)
	return nil
}

func (s *Server) clearDebugPhotos(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	if !s.App.Settings.DebugAllowed {
		return errNoDebug
	}
	writeJSON(w, 200, map[string]any{"removed": s.App.Diag.Clear()})
	return nil
}

// ---- sources and settings

func (s *Server) listSources(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	writeJSON(w, 200, map[string]any{"sources": s.App.Lookup.Sources(r.Context(), a.IsOwner()), "custom_order": s.App.Lookup.CustomOrder(r.Context())})
	return nil
}

// putSourceOrder serves PUT /sources/order {order: [names]}: the owner's
// order of sources; an empty list goes back to the automatic order.
func (s *Server) putSourceOrder(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in struct {
		Order []string `json:"order"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if err := s.App.Lookup.SetOrder(r.Context(), in.Order); err != nil {
		return err
	}
	return s.listSources(w, r, a)
}

func (s *Server) patchSource(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var u lookup.SourceUpdate
	if err := readJSON(r, &u); err != nil {
		return err
	}
	if err := s.App.Lookup.UpdateSource(r.Context(), r.PathValue("id"), u); err != nil {
		return err
	}
	return s.listSources(w, r, a)
}

func (s *Server) putCredential(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in struct {
		Secret string `json:"secret"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if err := s.App.Lookup.SetCredential(r.Context(), r.PathValue("id"), in.Secret); err != nil {
		return err
	}
	return s.listSources(w, r, a)
}

func (s *Server) testSource(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	msg, err := s.App.Lookup.Test(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"result": msg, "tested_at": time.Now().UTC().Format(time.RFC3339)})
	return nil
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	v, err := s.App.Settings.Get(r.Context(), r.PathValue("section"))
	if err != nil {
		return err
	}
	writeJSON(w, 200, v)
	return nil
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	b, err := readBody(r)
	if err != nil {
		return err
	}
	v, err := s.App.Settings.Put(r.Context(), r.PathValue("section"), b)
	if err != nil {
		return err
	}
	if r.PathValue("section") == "offline" {
		s.App.Lookup.RefreshGuard(r.Context())
	}
	writeJSON(w, 200, v)
	return nil
}

func (s *Server) detectFingerprint(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	c := s.App.Settings.Connection(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if c.LocalAddress == "" {
		return platform.Invalid("no_address", "Set the local address first.")
	}
	fp, err := app.DetectFingerprint(ctx, c.LocalAddress, c.LocalPort)
	if err != nil {
		return err
	}
	out := map[string]string{"cert_fingerprint": fp}
	// The remote address normally leads to the same DSM certificate. Many
	// routers cannot reach their own public address from inside, so an
	// unreachable remote address is only reported, never an error.
	if c.RemoteAddress != "" {
		rfp, err := app.DetectFingerprint(ctx, c.RemoteAddress, c.RemotePort)
		switch {
		case err != nil:
			out["remote_check"] = "unreachable"
		case rfp != fp:
			out["remote_check"] = "different"
		default:
			out["remote_check"] = "same"
		}
	}
	writeJSON(w, 200, out)
	return nil
}
