package httpapi

import (
	"net/http"

	"github.com/jkijewski/synlibris/backend/internal/backup"
	"github.com/jkijewski/synlibris/backend/internal/identity"
)

// listBackups is GET /api/v1/backups (EXP-070): the snapshots and the status.
func (s *Server) listBackups(w http.ResponseWriter, r *http.Request, _ identity.Actor) error {
	list, err := s.App.Backups.List()
	if err != nil {
		return err
	}
	if list == nil {
		list = []backup.Info{}
	}
	writeJSON(w, 200, map[string]any{"backups": list, "status": s.App.Backups.State()})
	return nil
}

// makeBackup is POST /api/v1/backups: a checked snapshot now.
func (s *Server) makeBackup(w http.ResponseWriter, r *http.Request, _ identity.Actor) error {
	info, err := s.App.Backups.Make(r.Context(), backup.Manual)
	if err != nil {
		return err
	}
	writeJSON(w, 201, info)
	return nil
}
