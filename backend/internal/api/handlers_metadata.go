package api

import (
	"context"
	"net/http"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

// --- Settings ---

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		settings, err := s.service.GetSettings(r.Context())
		writeResult(w, http.StatusOK, settings, err)
	case http.MethodPut:
		var req app.UpdateSettingsRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateSettings(r.Context(), req)
		writeResult(w, http.StatusOK, updated, err)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func handleReorder[Req any](w http.ResponseWriter, r *http.Request, reorder func(context.Context, Req) error) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req Req
	if !decodeJSONBody(w, r, &req) {
		return
	}
	writeResult(w, http.StatusOK, map[string]bool{"ok": true}, reorder(r.Context(), req))
}

// --- Categories ---

func (s *Server) handleCategories(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.PathValue("id") == "" {
		q := r.URL.Query()
		items, err := s.service.ListCategories(r.Context(), q.Get("direction"), parseBoolQuery(q.Get("includeInactive")))
		writeResult(w, http.StatusOK, map[string]any{"items": items}, err)
		return
	}
	handleResourceWrites(w, r, "category", s.service.CreateCategory, s.service.UpdateCategory, s.service.DeleteCategory)
}

func (s *Server) handleCategoriesReorder(w http.ResponseWriter, r *http.Request) {
	handleReorder(w, r, s.service.ReorderCategories)
}

// --- Accounts ---

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.PathValue("id") == "" {
		includeInactive := parseBoolQuery(r.URL.Query().Get("includeInactive"))
		items, err := s.service.ListAccounts(r.Context(), includeInactive)
		writeResult(w, http.StatusOK, map[string]any{"items": items}, err)
		return
	}
	handleResourceWrites(w, r, "account", s.service.CreateAccount, s.service.UpdateAccount, s.service.DeleteAccount)
}

func (s *Server) handleAccountsReorder(w http.ResponseWriter, r *http.Request) {
	handleReorder(w, r, s.service.ReorderAccounts)
}

// --- API Tokens ---

func (s *Server) handleTokens(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.service.ListAPITokens(r.Context())
		writeResult(w, http.StatusOK, map[string]any{"items": items}, err)
	case http.MethodPost:
		handleCreate(w, r, s.service.CreateAPIToken)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTokenDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := readPathID(w, r.PathValue("id"), "token")
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeDeleted(w, s.service.DeleteAPIToken(r.Context(), id))
}

func (s *Server) handleTokenRevoke(w http.ResponseWriter, r *http.Request) {
	id, ok := readPathID(w, r.PathValue("id"), "token")
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	revoked, err := s.service.RevokeAPIToken(r.Context(), id)
	writeResult(w, http.StatusOK, revoked, err)
}

// --- Operation Logs ---

func (s *Server) handleOperationLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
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
	writeResult(w, http.StatusOK, res, err)
}
