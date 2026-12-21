package httpapi

import (
	"net/http"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
)

// ---- places, series and values (CAT-080, CAT-090, CAT-100, CAT-120)

// listLocations answers the place labels and the library currency, so the
// apps know whether to show location fields at all (none until the first
// place exists) and how to label values.
func (s *Server) listLocations(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	l, err := s.App.Catalog.Locations(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"locations": l, "currency": s.App.Settings.Currency(r.Context())})
	return nil
}

type locationIn struct {
	Name string `json:"name"`
}

func (s *Server) createLocation(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in locationIn
	if err := readJSON(r, &in); err != nil {
		return err
	}
	l, err := s.App.Catalog.CreateLocation(r.Context(), a, in.Name)
	if err != nil {
		return err
	}
	writeJSON(w, 201, l)
	return nil
}

func (s *Server) patchLocation(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in locationIn
	if err := readJSON(r, &in); err != nil {
		return err
	}
	l, err := s.App.Catalog.RenameLocation(r.Context(), a, id, in.Name)
	if err != nil {
		return err
	}
	writeJSON(w, 200, l)
	return nil
}

func (s *Server) deleteLocation(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.App.Catalog.DeleteLocation(r.Context(), a, id); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

// moveItem is the Move purpose: the scanned item's copies go to a place.
func (s *Server) moveItem(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in catalog.MoveInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	it, err := s.App.Catalog.Move(r.Context(), a, id, in)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}

func (s *Server) listSeries(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	l, err := s.App.Catalog.SeriesList(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"series": l})
	return nil
}

func (s *Server) patchSeries(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in catalog.SeriesUpdate
	if err := readJSON(r, &in); err != nil {
		return err
	}
	sr, err := s.App.Catalog.UpdateSeries(r.Context(), a, in)
	if err != nil {
		return err
	}
	writeJSON(w, 200, sr)
	return nil
}
