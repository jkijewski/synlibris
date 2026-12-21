package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"strconv"

	"github.com/jkijewski/synlibris/backend/internal/exchange"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Exports, the import of an export and "Clear all data" (EXP-010..150).
// Web listener and owner session only: there is no export through the
// phone app or for scripts.

// POST /export {format, api_keys}: the file as a download.
func (s *Server) exportFile(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in struct {
		Format  string `json:"format"`
		APIKeys bool   `json:"api_keys"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	// build the file first: an error must not arrive as half a download
	var buf bytes.Buffer
	var name, ctype string
	switch in.Format {
	case "json":
		if err := s.App.Exchange.WriteZip(r.Context(), a, &buf, exchange.Options{APIKeys: in.APIKeys}); err != nil {
			return err
		}
		name, ctype = s.App.Exchange.FileName(), "application/zip"
	default:
		if _, ok := exchange.Formats[in.Format]; !ok {
			return platform.Invalid("bad_format", "Unknown export format.")
		}
		if err := s.App.Exchange.WriteTable(r.Context(), a, &buf, in.Format); err != nil {
			return err
		}
		name, ctype = s.App.Exchange.TableFileName(in.Format), "text/csv; charset=utf-8"
		if in.Format == exchange.TableXLSX {
			ctype = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		}
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(200)
	_, err := buf.WriteTo(w)
	return err
}

// POST /export/import?dry_run=1: the export file as the body.
func (s *Server) importExport(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, exchange.MaxImportBytes+1))
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return platform.Invalid("empty", "The file is empty.")
	}
	if len(b) > exchange.MaxImportBytes {
		return platform.Invalid("too_large", "The file is larger than 200 MB.")
	}
	ch, err := s.App.Exchange.Import(r.Context(), a, b, r.URL.Query().Get("dry_run") == "1")
	if err != nil {
		return err
	}
	writeJSON(w, 200, ch)
	return nil
}

// POST /library/clear {confirm: "DELETE"}.
func (s *Server) clearLibrary(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in struct {
		Confirm string `json:"confirm"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	out, err := s.App.Exchange.Clear(r.Context(), a, in.Confirm)
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}
