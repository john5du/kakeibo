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
	switch r.Method {
	case http.MethodGet:
		filter, err := s.parseTransactionFilter(r)
		if err != nil {
			writeAppError(w, err)
			return
		}
		res, err := s.service.ListTransactions(r.Context(), filter)
		writeResult(w, http.StatusOK, res, err)
	case http.MethodPost:
		var req app.CreateTransactionRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		if req.IsTrip.Bool() {
			created, duplicate, err := s.service.CreateActiveTripExpense(r.Context(), req)
			writeEntryResult(w, created, duplicate, err)
			return
		}
		created, duplicate, err := s.service.CreateTransaction(r.Context(), req)
		writeEntryResult(w, created, duplicate, err)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTransactionNoteSuggestions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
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
	writeResult(w, http.StatusOK, map[string]any{"items": items}, err)
}

func (s *Server) handleTransactionByID(w http.ResponseWriter, r *http.Request) {
	id, ok := readPathID(w, r.PathValue("id"), "transaction")
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		item, err := s.service.GetTransaction(r.Context(), id)
		writeResult(w, http.StatusOK, item, err)
	case http.MethodPut:
		handleUpdate(w, r, id, s.service.UpdateTransaction)
	case http.MethodDelete:
		writeDeleted(w, s.service.DeleteTransaction(r.Context(), id))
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
	year, err := parseOptionalIntQuery(r.URL.Query().Get("year"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid year")
		return
	}
	data, err := s.service.GetYearlyAnalytics(r.Context(), year)
	writeResult(w, http.StatusOK, data, err)
}

func (s *Server) handleAnalyticsMonthly(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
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
	writeResult(w, http.StatusOK, data, err)
}
