package api

import (
	"net/http"

	"kakeibo/backend/internal/app"
)

func (s *Server) handleRecurringRules(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	var id int64
	if raw := r.PathValue("id"); raw != "" {
		var ok bool
		if id, ok = parsePositiveID(raw); !ok {
			writeError(w, http.StatusBadRequest, "invalid recurring rule id")
			return
		}
	}

	switch {
	case id == 0 && r.Method == http.MethodGet:
		items, err := s.service.ListRecurringRules(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case id == 0 && r.Method == http.MethodPost, id != 0 && r.Method == http.MethodPut:
		var req app.RecurringRuleRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		item, err := s.service.SaveRecurringRule(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusOK
		if id == 0 {
			status = http.StatusCreated
		}
		writeJSON(w, status, item)
	case id != 0 && r.Method == http.MethodDelete:
		if err := s.service.DeleteRecurringRule(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
