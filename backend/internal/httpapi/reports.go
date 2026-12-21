package httpapi

import (
	"bytes"
	"net/http"
	"strconv"

	"github.com/jkijewski/synlibris/backend/internal/exchange"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/reports"
)

// GET /reports/{name}?media=&status=&format=json|csv|xlsx (SRCH-060..100):
// the web UI's Reports page, owner only.
func (s *Server) report(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	q := r.URL.Query()
	rep, err := s.App.Reports.Make(r.Context(), a, reports.Query{Name: r.PathValue("name"), Media: q.Get("media"), Status: q.Get("status")})
	if err != nil {
		return err
	}
	format := q.Get("format")
	if format == "" || format == "json" {
		writeJSON(w, 200, rep)
		return nil
	}
	var buf bytes.Buffer
	var ctype string
	switch format {
	case "csv":
		ctype = "text/csv; charset=utf-8"
		err = exchange.WriteTableCSV(&buf, rep.Table())
	case "xlsx":
		ctype = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		err = exchange.WriteTableXLSX(&buf, "Report", rep.Table())
	default:
		return platform.Invalid("bad_format", "Format is json, csv or xlsx.")
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", `attachment; filename="`+s.App.Reports.FileName(rep.Name, format)+`"`)
	h.Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(200)
	_, err = buf.WriteTo(w)
	return err
}
