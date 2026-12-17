package api

import (
	"net/http"

	"jobcard/internal/core"
)

func (s *Server) createService(w http.ResponseWriter, r *http.Request) {
	var in core.ServiceCreateInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	item, err := s.Svc.CreateCatalogueService(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) createServiceCategory(w http.ResponseWriter, r *http.Request) {
	var in core.ServiceCategoryInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	item, err := s.Svc.CreateServiceCategory(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) updateServiceCategory(w http.ResponseWriter, r *http.Request) {
	var in core.ServiceCategoryUpdateInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	item, err := s.Svc.UpdateServiceCategory(r.PathValue("key"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteServiceCategory(w http.ResponseWriter, r *http.Request) {
	if err := s.Svc.DeleteServiceCategory(r.PathValue("key")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
