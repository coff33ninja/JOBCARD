package api

import (
	"net/http"

	"jobcard/internal/core"
)

func (s *Server) listContracts(w http.ResponseWriter, r *http.Request) {
	contracts, err := s.Svc.ListContracts(core.ContractFilter{
		Status:   r.URL.Query().Get("status"),
		ClientID: r.URL.Query().Get("clientId"),
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, contracts)
}

func (s *Server) createContract(w http.ResponseWriter, r *http.Request) {
	key, err := requireIdempotencyKey(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in core.ContractInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = key
	contract, err := s.Svc.CreateContract(in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, contract)
}

func (s *Server) getContract(w http.ResponseWriter, r *http.Request) {
	contract, err := s.Svc.GetContract(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, contract)
}

func (s *Server) updateContract(w http.ResponseWriter, r *http.Request) {
	var in core.ContractInput
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	contract, err := s.Svc.UpdateContract(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, contract)
}

func (s *Server) setContractStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	contract, err := s.Svc.SetContractStatus(r.PathValue("id"), in.Status)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, contract)
}
