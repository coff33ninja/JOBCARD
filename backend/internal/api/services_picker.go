package api

import (
	"net/http"

	"jobcard/internal/core"
)

// addServicesToDocument appends catalogue services to an unissued draft and returns the updated document.
func (s *Server) addServicesToDocument(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		Services []core.ServiceSelection `json:"services"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	d, err := s.Svc.AddServicesToDocument(r.PathValue("id"), in.Services, key)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}
