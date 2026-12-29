package api

import (
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

// --- Settings ---

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		settings, err := s.service.GetSettings(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	case http.MethodPut:
		var req app.UpdateSettingsRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateSettings(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// --- Categories ---

func (s *Server) handleCategories(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		direction := r.URL.Query().Get("direction")
		includeInactive := parseBoolQuery(r.URL.Query().Get("includeInactive"))
		items, err := s.service.ListCategories(r.Context(), direction, includeInactive)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req app.CreateCategoryRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateCategory(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleCategoriesReorder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	var req app.ReorderCategoriesRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if err := s.service.ReorderCategories(r.Context(), req); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCategoryByID(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/categories/")
	if strings.Contains(rest, "/") {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}
	id, ok := parsePositiveID(rest)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid category id")
		return
	}

	switch r.Method {
	case http.MethodPut:
		var req app.UpdateCategoryRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateCategory(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteCategory(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// --- Accounts ---

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		includeInactive := parseBoolQuery(r.URL.Query().Get("includeInactive"))
		items, err := s.service.ListAccounts(r.Context(), includeInactive)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req app.CreateAccountRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateAccount(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleAccountsReorder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	var req app.ReorderAccountsRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if err := s.service.ReorderAccounts(r.Context(), req); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAccountByID(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/accounts/")
	if strings.Contains(rest, "/") {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}
	id, ok := parsePositiveID(rest)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid account id")
		return
	}

	switch r.Method {
	case http.MethodPut:
		var req app.UpdateAccountRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateAccount(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteAccount(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// --- API Tokens ---

func (s *Server) handleTokens(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.service.ListAPITokens(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req app.CreateAPITokenRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateAPIToken(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTokenByID(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/tokens/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}
	id, ok := parsePositiveID(parts[0])
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid token id")
		return
	}

	switch len(parts) {
	case 1:
		if r.Method != http.MethodDelete {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if err := s.service.DeleteAPIToken(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	case 2:
		if parts[1] != "revoke" {
			writeError(w, http.StatusNotFound, "route not found")
			return
		}
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		revoked, err := s.service.RevokeAPIToken(r.Context(), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, revoked)
	default:
		writeError(w, http.StatusNotFound, "route not found")
	}
}

// --- Operation Logs ---

func (s *Server) handleOperationLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	q := r.URL.Query()
	page, err := parseOptionalIntQuery(q.Get("page"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid page")
		return
	}
	pageSize, err := parseOptionalIntQuery(q.Get("pageSize"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid pageSize")
		return
	}
	startTime, endTime, err := s.service.ParseDateRange(q.Get("startDate"), q.Get("endDate"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	res, err := s.service.ListOperationLogs(r.Context(), domain.OperationLogFilter{
		Source:       q.Get("source"),
		ResourceType: q.Get("resourceType"),
		Action:       q.Get("action"),
		StartTime:    startTime,
		EndTime:      endTime,
		Query:        q.Get("q"),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
