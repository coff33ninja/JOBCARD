// Package api exposes the service catalogue over HTTP.
package api

import (
	"net/http"

	"jobcard/internal/core"
)

func (s *Server) listServices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := core.ServiceFilter{
		Category:        q.Get("category"),
		DeliveryMode:    q.Get("deliveryMode"),
		PriceBasis:      q.Get("priceBasis"),
		Query:           q.Get("q"),
		IncludeInactive: q.Get("includeInactive") == "true" || q.Get("active") == "false",
	}
	items, err := s.Svc.ListServices(f)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) listServiceCategories(w http.ResponseWriter, _ *http.Request) {
	items, err := s.Svc.ListServiceCategories()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) getService(w http.ResponseWriter, r *http.Request) {
	item, err := s.Svc.GetService(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) listServiceUsage(w http.ResponseWriter, _ *http.Request) {
	items, err := s.Svc.ListServiceUsage(8)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}
