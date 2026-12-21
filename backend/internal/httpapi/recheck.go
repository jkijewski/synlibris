package httpapi

import (
	"net/http"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/recheck"
)

// GET /admin/recheck: the current or last "Check catalogues again" run and
// its results (LKP-180).
func (s *Server) recheckStatus(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	st, err := s.App.Recheck.Status(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, st)
	return nil
}

// POST /admin/recheck {mode, scope, filter, item_ids, pace_seconds}.
func (s *Server) recheckStart(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in recheck.Options
	if err := readJSON(r, &in); err != nil {
		return err
	}
	run, err := s.App.Recheck.Start(r.Context(), a, in)
	if err != nil {
		return err
	}
	writeJSON(w, 201, run)
	return nil
}

// recheckAction serves POST /admin/recheck/pause|resume|cancel.
func (s *Server) recheckAction(act string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
		run, err := s.App.Recheck.Control(r.Context(), a, act)
		if err != nil {
			return err
		}
		writeJSON(w, 200, run)
		return nil
	}
}
