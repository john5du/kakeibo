package api

import (
	"fmt"
	"net/http"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

func (s *Server) handleIngestOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	res, err := s.service.GetIngestOptions(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleIngestTransaction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	var req app.IngestTransactionRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	actor, _ := domain.OperationActorFromContext(r.Context())
	res, err := s.service.IngestTransaction(r.Context(), actor.CallerID(), req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	status := http.StatusCreated
	if res.Duplicate {
		status = http.StatusOK
	}
	writeJSON(w, status, res)
}

func (s *Server) handleIngestTrip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	var req app.IngestTripRequest
	if !decodeOptionalJSONBody(w, r, &req) {
		return
	}
	res, err := s.service.IngestTripControl(r.Context(), req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	status := http.StatusOK
	if res.Action == "start" {
		status = http.StatusCreated
	}
	writeJSON(w, status, res)
}

func (s *Server) handleImportBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	var req domain.ImportBundleRequest
	if !decodeJSONBodyWithLimit(w, r, &req, importMaxBodyBytes, false) {
		return
	}
	res, err := s.service.ImportBundle(r.Context(), req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	filter, err := s.parseTransactionFilter(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	data, filename, err := s.service.ExportTransactionsCSV(r.Context(), filter)
	if err != nil {
		writeAppError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleExportJSON(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	backup, filename, err := s.service.ExportFullBackup(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	writeJSON(w, http.StatusOK, backup)
}
