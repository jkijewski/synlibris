package httpapi

import (
	"io"
	"net/http"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/importer"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// POST /imports/files?name=…: the raw file; answers with the detected
// mapping and the dry run (IMP-010..030).
func (s *Server) uploadImport(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, importer.MaxFileBytes+1))
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return platform.Invalid("empty", "The file is empty.")
	}
	p, err := s.App.Import.Upload(r.Context(), a, r.URL.Query().Get("name"), b)
	if err != nil {
		return err
	}
	writeJSON(w, 200, p)
	return nil
}

// POST /imports/preview {token, mapping}: dry run with the owner's mapping.
func (s *Server) previewImport(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in struct {
		Token   string            `json:"token"`
		Mapping map[string]string `json:"mapping"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	p, err := s.App.Import.Remap(r.Context(), a, in.Token, in.Mapping)
	if err != nil {
		return err
	}
	writeJSON(w, 200, p)
	return nil
}

// POST /imports {token, mapping, decisions}: one batch (IMP-040).
func (s *Server) commitImport(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in struct {
		Token     string             `json:"token"`
		Mapping   map[string]string  `json:"mapping"`
		Decisions importer.Decisions `json:"decisions"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	b, err := s.App.Import.Commit(r.Context(), a, in.Token, in.Mapping, in.Decisions)
	if err != nil {
		return err
	}
	writeJSON(w, 201, b)
	return nil
}

func (s *Server) listImports(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	bs, err := s.App.Import.List(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"imports": bs})
	return nil
}

// importReport serves GET /imports/{id}/report: the bad-ISBN report (IMP-080).
func (s *Server) importReport(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	rows, err := s.App.Import.Report(r.Context(), a, id)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"rows": rows})
	return nil
}

// importAccept serves POST /imports/{id}/report/{item}/accept {isbn}: the
// owner takes the proposed edition or one of those listed (IMP-080).
func (s *Server) importAccept(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	item := r.PathValue("item")
	if !platform.ValidID(item) {
		return platform.NotFound("No such record.")
	}
	var in struct {
		ISBN string `json:"isbn"`
	}
	if r.ContentLength != 0 {
		if err := readJSON(r, &in); err != nil {
			return err
		}
	}
	row, err := s.App.Import.Accept(r.Context(), a, id, item, in.ISBN)
	if err != nil {
		return err
	}
	writeJSON(w, 200, row)
	return nil
}

// importAction serves POST /imports/{id}/undo|pause|resume|recheck.
func (s *Server) importAction(act string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
		id, err := pathID(r)
		if err != nil {
			return err
		}
		var b *importer.Batch
		switch act {
		case "undo":
			b, err = s.App.Import.Undo(r.Context(), a, id)
		case "pause":
			b, err = s.App.Import.Pause(r.Context(), a, id)
		case "recheck":
			b, err = s.App.Import.Recheck(r.Context(), a, id)
		default:
			b, err = s.App.Import.Resume(r.Context(), a, id)
		}
		if err != nil {
			return err
		}
		writeJSON(w, 200, b)
		return nil
	}
}
