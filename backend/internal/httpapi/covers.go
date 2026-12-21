package httpapi

import (
	"net/http"

	"github.com/jkijewski/synlibris/backend/internal/covers"
	"github.com/jkijewski/synlibris/backend/internal/identity"
)

// GET /admin/cover-fetch: items without a cover and the latest run (LKP-160).
func (s *Server) coverFetchStatus(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	st, err := s.App.Covers.Status(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, st)
	return nil
}

// POST /admin/cover-fetch {media_type, added_after, added_before, include_checked, pace_seconds}.
func (s *Server) coverFetchStart(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in covers.Options
	if err := readJSON(r, &in); err != nil {
		return err
	}
	run, err := s.App.Covers.Start(r.Context(), a, in)
	if err != nil {
		return err
	}
	writeJSON(w, 201, run)
	return nil
}

// coverFetchAction serves POST /admin/cover-fetch/pause|resume|cancel.
func (s *Server) coverFetchAction(act string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
		run, err := s.App.Covers.Control(r.Context(), a, act)
		if err != nil {
			return err
		}
		writeJSON(w, 200, run)
		return nil
	}
}
