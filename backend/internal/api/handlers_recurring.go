package api

import (
	"net/http"

	"kakeibo/backend/internal/app"
)

func (s *Server) handleRecurringRules(w http.ResponseWriter, r *http.Request) {
	var id int64
	if raw := r.PathValue("id"); raw != "" {
		var ok bool
		if id, ok = readPathID(w, raw, "recurring rule"); !ok {
			return
		}
	}

	switch {
	case id == 0 && r.Method == http.MethodGet:
		items, err := s.service.ListRecurringRules(r.Context())
		writeResult(w, http.StatusOK, map[string]any{"items": items}, err)
	case id == 0 && r.Method == http.MethodPost, id != 0 && r.Method == http.MethodPut:
		var req app.RecurringRuleRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		item, err := s.service.SaveRecurringRule(r.Context(), id, req)
		status := http.StatusOK
		if id == 0 {
			status = http.StatusCreated
		}
		writeResult(w, status, item, err)
	case id != 0 && r.Method == http.MethodDelete:
		writeDeleted(w, s.service.DeleteRecurringRule(r.Context(), id))
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
