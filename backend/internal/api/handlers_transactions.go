package api

import (
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

func (s *Server) parseTransactionFilter(r *http.Request) (domain.TransactionFilter, error) {
	q := r.URL.Query()
	year, err := parseOptionalIntQuery(q.Get("year"))
	if err != nil {
		return domain.TransactionFilter{}, domain.ErrBadRequest
	}
	month, err := parseOptionalIntQuery(q.Get("month"))
	if err != nil {
		return domain.TransactionFilter{}, domain.ErrBadRequest
	}
	catID, err := parseOptionalInt64Query(q.Get("categoryId"))
	if err != nil {
		return domain.TransactionFilter{}, domain.ErrBadRequest
	}
	accID, err := parseOptionalInt64Query(q.Get("accountId"))
	if err != nil {
		return domain.TransactionFilter{}, domain.ErrBadRequest
	}
	page, err := parseOptionalIntQuery(q.Get("page"))
	if err != nil {
		return domain.TransactionFilter{}, domain.ErrBadRequest
	}
	pageSize, err := parseOptionalIntQuery(q.Get("pageSize"))
	if err != nil {
		return domain.TransactionFilter{}, domain.ErrBadRequest
	}

	startTime, endTime, err := s.service.ParseDateRange(q.Get("startDate"), q.Get("endDate"))
	if err != nil {
		return domain.TransactionFilter{}, err
	}

	return domain.TransactionFilter{
		Year:       year,
		Month:      month,
		StartTime:  startTime,
		EndTime:    endTime,
		Direction:  q.Get("direction"),
		CategoryID: catID,
		AccountID:  accID,
		Currency:   q.Get("currency"),
		Query:      q.Get("q"),
		SourceType: strings.TrimSpace(q.Get("sourceType")),
		Page:       page,
		PageSize:   pageSize,
	}, nil
}

func (s *Server) handleTransactions(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		filter, err := s.parseTransactionFilter(r)
		if err != nil {
			writeAppError(w, err)
			return
		}
		res, err := s.service.ListTransactions(r.Context(), filter)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	case http.MethodPost:
		var req app.CreateTransactionRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		if req.IsTrip.Bool() {
			created, duplicate, err := s.service.CreateActiveTripExpense(r.Context(), req)
			if err != nil {
				writeAppError(w, err)
				return
			}
			status := http.StatusCreated
			if duplicate {
				status = http.StatusOK
			}
			writeJSON(w, status, created)
			return
		}
		created, duplicate, err := s.service.CreateTransaction(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusCreated
		if duplicate {
			status = http.StatusOK
		}
		writeJSON(w, status, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTransactionNoteSuggestions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	q := r.URL.Query()
	catID, err := parseOptionalInt64Query(q.Get("categoryId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid categoryId")
		return
	}
	limit, err := parseOptionalIntQuery(q.Get("limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid limit")
		return
	}
	items, err := s.service.NoteSuggestions(r.Context(), q.Get("q"), q.Get("direction"), catID, limit)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleTransactionByID(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/transactions/")
	if strings.Contains(rest, "/") {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}
	id, ok := parsePositiveID(rest)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid transaction id")
		return
	}

	switch r.Method {
	case http.MethodGet:
		item, err := s.service.GetTransaction(r.Context(), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodPut:
		var req app.UpdateTransactionRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateTransaction(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteTransaction(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// --- Analytics ---

func (s *Server) handleAnalyticsYearly(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	year, err := parseOptionalIntQuery(r.URL.Query().Get("year"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid year")
		return
	}
	data, err := s.service.GetYearlyAnalytics(r.Context(), year)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleAnalyticsMonthly(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	q := r.URL.Query()
	year, err := parseOptionalIntQuery(q.Get("year"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid year")
		return
	}
	month, err := parseOptionalIntQuery(q.Get("month"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid month")
		return
	}
	data, err := s.service.GetMonthlyAnalytics(r.Context(), year, month)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}
