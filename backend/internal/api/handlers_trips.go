package api

import (
	"net/http"

	"kakeibo/backend/internal/app"
)

func (s *Server) handleTrips(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleTripItem(w http.ResponseWriter, r *http.Request) {
	tripID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid trip id")
		return
	}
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

func (s *Server) handleTripExpenses(w http.ResponseWriter, r *http.Request) {
	tripID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid trip id")
		return
	}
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

func (s *Server) handleTripExpenseByID(w http.ResponseWriter, r *http.Request) {
	tripID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid trip id")
		return
	}
	expenseID, ok := parsePositiveID(r.PathValue("expenseId"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid expense id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.TripExpenseRequest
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

func (s *Server) handleTripSettle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	tripID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid trip id")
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

func (s *Server) handleTripUnsettle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	tripID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid trip id")
		return
	}
	detail, err := s.service.UnsettleTrip(r.Context(), tripID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
