package api

import (
	"net/http"
	"strings"

	"jobcard/internal/core"
)

func includeArchived(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("includeArchived")), "true")
}

func (s *Server) listSuppliers(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListSuppliers(includeArchived(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createSupplier(w http.ResponseWriter, r *http.Request) {
	var in core.SupplierInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.CreateSupplier(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) updateSupplier(w http.ResponseWriter, r *http.Request) {
	var in core.SupplierInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.UpdateSupplier(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) archiveSupplier(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.SetSupplierArchived(r.PathValue("id"), true)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) restoreSupplier(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.SetSupplierArchived(r.PathValue("id"), false)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) listCouriers(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListCouriers(includeArchived(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createCourier(w http.ResponseWriter, r *http.Request) {
	var in core.CourierInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.CreateCourier(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) updateCourier(w http.ResponseWriter, r *http.Request) {
	var in core.CourierInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.UpdateCourier(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) archiveCourier(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.SetCourierArchived(r.PathValue("id"), true)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) restoreCourier(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.SetCourierArchived(r.PathValue("id"), false)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) listCourierServices(w http.ResponseWriter, r *http.Request) {
	values, err := s.Svc.ListCourierServices(r.PathValue("id"), includeArchived(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createCourierService(w http.ResponseWriter, r *http.Request) {
	var in core.CourierServiceInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.CreateCourierService(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) updateCourierService(w http.ResponseWriter, r *http.Request) {
	var in core.CourierServiceInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.UpdateCourierService(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) archiveCourierService(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.SetCourierServiceArchived(r.PathValue("id"), true)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) restoreCourierService(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.SetCourierServiceArchived(r.PathValue("id"), false)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
