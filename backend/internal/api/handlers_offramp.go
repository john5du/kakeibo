package api

import (
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

func (s *Server) handleOfframpWorkspace(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ws, err := s.service.GetOfframpWorkspace(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

func (s *Server) handleOfframpLedgerSync(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	accID, err := parseOptionalInt64Query(q.Get("accountId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid accountId")
		return
	}
	includeTrips := true
	if raw := strings.TrimSpace(q.Get("includeTrips")); raw != "" {
		includeTrips = parseBoolQuery(raw)
	}
	preview, err := s.service.PreviewOfframpLedgerSync(r.Context(), app.OfframpLedgerSyncQuery{
		ChannelCode:  q.Get("channelCode"),
		AccountID:    accID,
		Currency:     q.Get("currency"),
		Period:       q.Get("period"),
		StartDate:    q.Get("startDate"),
		EndDate:      q.Get("endDate"),
		IncludeTrips: includeTrips,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleOfframpSettings(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req app.UpdateOfframpSettingsRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	updated, err := s.service.UpdateOfframpSettings(r.Context(), req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleOfframpChannels(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req app.SaveOfframpChannelRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateOfframpChannel(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid channel id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.SaveOfframpChannelRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateOfframpChannel(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteOfframpChannel(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpCashbackRules(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req app.SaveOfframpCashbackRuleRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateOfframpCashbackRule(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid cashback rule id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.SaveOfframpCashbackRuleRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateOfframpCashbackRule(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteOfframpCashbackRule(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpCostPeriods(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req app.SaveOfframpCostPeriodRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateOfframpCostPeriod(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid cost period id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.SaveOfframpCostPeriodRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateOfframpCostPeriod(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteOfframpCostPeriod(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpBatches(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req app.SaveOfframpBatchRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateOfframpBatch(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid batch id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.SaveOfframpBatchRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateOfframpBatch(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteOfframpBatch(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpHKDUsages(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req app.SaveOfframpHKDUsageRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateOfframpHKDUsage(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid hkd usage id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.SaveOfframpHKDUsageRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateOfframpHKDUsage(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteOfframpHKDUsage(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpUSDTUsages(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req app.SaveOfframpUSDTUsageRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateOfframpUSDTUsage(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid usdt usage id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.SaveOfframpUSDTUsageRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateOfframpUSDTUsage(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteOfframpUSDTUsage(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpReconciliations(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req app.SaveOfframpReconciliationRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateOfframpReconciliation(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid reconciliation id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.SaveOfframpReconciliationRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateOfframpReconciliation(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteOfframpReconciliation(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpImport(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req domain.OfframpImportRequest
	if !decodeJSONBodyWithLimit(w, r, &req, importMaxBodyBytes, false) {
		return
	}
	res, err := s.service.ImportOfframpBundle(r.Context(), req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
