package api

import (
	"net/http"

	"kakeibo/backend/internal/app"
)

func (s *Server) handleTrips(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.service.ListTrips(r.Context())
		writeResult(w, http.StatusOK, map[string]any{"items": items}, err)
	case http.MethodPost:
		handleCreate(w, r, s.service.CreateTrip)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTripItem(w http.ResponseWriter, r *http.Request) {
	tripID, ok := readPathID(w, r.PathValue("id"), "trip")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		order := r.URL.Query().Get("order")
		detail, err := s.service.GetTripDetail(r.Context(), tripID, order)
		writeResult(w, http.StatusOK, detail, err)
	case http.MethodPut:
		handleUpdate(w, r, tripID, s.service.UpdateTrip)
	case http.MethodDelete:
		force := parseBoolQuery(r.URL.Query().Get("force"))
		writeDeleted(w, s.service.DeleteTrip(r.Context(), tripID, force))
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTripExpenses(w http.ResponseWriter, r *http.Request) {
	tripID, ok := readPathID(w, r.PathValue("id"), "trip")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.service.ListTripExpenses(r.Context(), tripID, r.URL.Query().Get("order"))
		writeResult(w, http.StatusOK, map[string]any{"items": items}, err)
	case http.MethodPost:
		var req app.CreateTripExpenseRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, duplicate, err := s.service.CreateTripExpense(r.Context(), tripID, req)
		writeEntryResult(w, created, duplicate, err)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTripExpenseByID(w http.ResponseWriter, r *http.Request) {
	tripID, ok := readPathID(w, r.PathValue("id"), "trip")
	if !ok {
		return
	}
	expenseID, ok := readPathID(w, r.PathValue("expenseId"), "expense")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req app.TripExpenseRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := s.service.UpdateTripExpense(r.Context(), tripID, expenseID, req)
		writeResult(w, http.StatusOK, updated, err)
	case http.MethodDelete:
		writeDeleted(w, s.service.DeleteTripExpense(r.Context(), tripID, expenseID))
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleTripSettle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	tripID, ok := readPathID(w, r.PathValue("id"), "trip")
	if !ok {
		return
	}
	var req app.SettleTripRequest
	if !decodeOptionalJSONBody(w, r, &req) {
		return
	}
	detail, err := s.service.SettleTrip(r.Context(), tripID, req)
	writeResult(w, http.StatusOK, detail, err)
}

func (s *Server) handleTripUnsettle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	tripID, ok := readPathID(w, r.PathValue("id"), "trip")
	if !ok {
		return
	}
	detail, err := s.service.UnsettleTrip(r.Context(), tripID)
	writeResult(w, http.StatusOK, detail, err)
}
