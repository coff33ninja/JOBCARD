// Package api exposes stock inventory operations over HTTP.
package api

import (
	"net/http"

	"jobcard/internal/core"
)

func (s *Server) listStockItems(w http.ResponseWriter, _ *http.Request) {
	items, err := s.Svc.ListStockItems()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createStockIntake(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in core.StockIntakeInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = key
	items, err := s.Svc.CreateStockIntake(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, items)
}

func (s *Server) assignStock(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		ClientID string `json:"clientId"`
		Quantity int    `json:"quantity"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	result, err := s.Svc.AllocateStockWithIdempotency(r.PathValue("id"), in.ClientID, in.Quantity, key)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) reverseStockAllocation(w http.ResponseWriter, r *http.Request) {
	var in core.StockAllocationReversalInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = r.Header.Get("Idempotency-Key")
	result, err := s.Svc.ReverseStockAllocation(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) adjustStock(w http.ResponseWriter, r *http.Request) {
	var in core.StockAdjustmentInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = r.Header.Get("Idempotency-Key")
	result, err := s.Svc.AdjustStock(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listStockAdjustments(w http.ResponseWriter, _ *http.Request) {
	adjustments, err := s.Svc.ListStockAdjustments()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, adjustments)
}

func (s *Server) listStockSerials(w http.ResponseWriter, _ *http.Request) {
	values, err := s.Svc.ListStockSerials()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) recordStockSerialEvent(w http.ResponseWriter, r *http.Request) {
	var input core.StockSerialEventInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.RecordStockSerialEvent(r.PathValue("id"), input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) listStockReservations(w http.ResponseWriter, _ *http.Request) {
	values, err := s.Svc.ListStockReservations()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

func (s *Server) createStockReservation(w http.ResponseWriter, r *http.Request) {
	var input core.StockReservationInput
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	input.IdempotencyKey = r.Header.Get("Idempotency-Key")
	value, err := s.Svc.CreateStockReservation(input)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) setStockReservationStatus(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status core.StockReservationStatus `json:"status"`
		Note   string                      `json:"note"`
	}
	if err := decode(r, &input); err != nil {
		writeErr(w, err)
		return
	}
	value, err := s.Svc.SetStockReservationStatus(r.PathValue("id"), input.Status, input.Note)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (s *Server) convertStockReservation(w http.ResponseWriter, r *http.Request) {
	value, err := s.Svc.ConvertStockReservation(r.PathValue("id"), r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func (s *Server) listStockAllocations(w http.ResponseWriter, _ *http.Request) {
	allocations, err := s.Svc.ListStockAllocations()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, allocations)
}
