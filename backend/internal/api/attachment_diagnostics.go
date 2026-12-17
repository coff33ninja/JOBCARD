package api

import "net/http"

func (s *Server) attachmentDiagnostics(w http.ResponseWriter, _ *http.Request) {
	report, err := s.Svc.DiagnoseAttachments()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
