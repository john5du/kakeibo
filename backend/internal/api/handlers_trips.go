package api

import (
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
)

func (s *Server) handleTrips(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.service.ListTrips(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req app.CreateTripRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := s.service.CreateTrip(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTripRoute(w http.ResponseWriter, r *http.Request) {
	if s.service == nil {
		writeError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/trips/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}

	tripID, ok := parsePositiveID(parts[0])
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid trip id")
		return
	}

	switch len(parts) {
	case 1:
		s.handleTripItem(w, r, tripID)
	case 2:
		switch parts[1] {
		case "expenses":
			s.handleTripExpenses(w, r, tripID)
		case "settle":
			s.handleTripSettle(w, r, tripID)
		case "unsettle":
			s.handleTripUnsettle(w, r, tripID)
		default:
			writeError(w, http.StatusNotFound, "route not found")
		}
	case 3:
		if parts[1] != "expenses" {
			writeError(w, http.StatusNotFound, "route not found")
			return
		}
		expenseID, ok := parsePositiveID(parts[2])
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid expense id")
			return
		}
		s.handleTripExpenseByID(w, r, tripID, expenseID)
	default:
		writeError(w, http.StatusNotFound, "route not found")
	}
}

func (s *Server) handleTripItem(w http.ResponseWriter, r *http.Request, tripID int64) {
	switch r.Method {
	case http.MethodGet:
		order := r.URL.Query().Get("order")
		detail, err := s.service.GetTripDetail(r.Context(), tripID, order)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	case http.MethodPut:
		var req app.UpdateTripRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateTrip(r.Context(), tripID, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		force := parseBoolQuery(r.URL.Query().Get("force"))
		if err := s.service.DeleteTrip(r.Context(), tripID, force); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTripExpenses(w http.ResponseWriter, r *http.Request, tripID int64) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.service.ListTripExpenses(r.Context(), tripID, r.URL.Query().Get("order"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req app.CreateTripExpenseRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, duplicate, err := s.service.CreateTripExpense(r.Context(), tripID, req)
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

func (s *Server) handleTripExpenseByID(w http.ResponseWriter, r *http.Request, tripID int64, expenseID int64) {
	switch r.Method {
	case http.MethodPut:
		var req app.UpdateTripExpenseRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateTripExpense(r.Context(), tripID, expenseID, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteTripExpense(r.Context(), tripID, expenseID); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTripSettle(w http.ResponseWriter, r *http.Request, tripID int64) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req app.SettleTripRequest
	if !decodeOptionalJSONBody(w, r, &req) {
		return
	}
	detail, err := s.service.SettleTrip(r.Context(), tripID, req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleTripUnsettle(w http.ResponseWriter, r *http.Request, tripID int64) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	detail, err := s.service.UnsettleTrip(r.Context(), tripID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
