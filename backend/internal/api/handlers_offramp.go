package api

import (
	"context"
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

func handleOfframpCRUD[Req any, Resp any](
	w http.ResponseWriter,
	r *http.Request,
	idLabel string,
	createFn func(context.Context, Req) (Resp, error),
	updateFn func(context.Context, int64, Req) (Resp, error),
	deleteFn func(context.Context, int64) error,
) {
	idRaw := r.PathValue("id")
	if idRaw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req Req
		if !decodeJSONBody(w, r, &req) {
			return
		}
		created, err := createFn(r.Context(), req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		return
	}

	id, ok := parsePositiveID(idRaw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid "+idLabel+" id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req Req
		if !decodeJSONBody(w, r, &req) {
			return
		}
		updated, err := updateFn(r.Context(), id, req)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := deleteFn(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleOfframpWorkspace(w http.ResponseWriter, r *http.Request) {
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
	handleOfframpCRUD(w, r, "channel",
		s.service.CreateOfframpChannel,
		s.service.UpdateOfframpChannel,
		s.service.DeleteOfframpChannel,
	)
}

func (s *Server) handleOfframpCashbackRules(w http.ResponseWriter, r *http.Request) {
	handleOfframpCRUD(w, r, "cashback rule",
		s.service.CreateOfframpCashbackRule,
		s.service.UpdateOfframpCashbackRule,
		s.service.DeleteOfframpCashbackRule,
	)
}

func (s *Server) handleOfframpCostPeriods(w http.ResponseWriter, r *http.Request) {
	handleOfframpCRUD(w, r, "cost period",
		s.service.CreateOfframpCostPeriod,
		s.service.UpdateOfframpCostPeriod,
		s.service.DeleteOfframpCostPeriod,
	)
}

func (s *Server) handleOfframpBatches(w http.ResponseWriter, r *http.Request) {
	handleOfframpCRUD(w, r, "batch",
		s.service.CreateOfframpBatch,
		s.service.UpdateOfframpBatch,
		s.service.DeleteOfframpBatch,
	)
}

func (s *Server) handleOfframpHKDUsagesBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req app.BatchCreateOfframpHKDUsagesRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	created, err := s.service.BatchCreateOfframpHKDUsages(r.Context(), req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": created})
}

func (s *Server) handleOfframpHKDUsages(w http.ResponseWriter, r *http.Request) {
	handleOfframpCRUD(w, r, "hkd usage",
		s.service.CreateOfframpHKDUsage,
		s.service.UpdateOfframpHKDUsage,
		s.service.DeleteOfframpHKDUsage,
	)
}

func (s *Server) handleOfframpUSDTUsagesBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req app.BatchCreateOfframpUSDTUsagesRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	created, err := s.service.BatchCreateOfframpUSDTUsages(r.Context(), req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": created})
}

func (s *Server) handleOfframpUSDTUsages(w http.ResponseWriter, r *http.Request) {
	handleOfframpCRUD(w, r, "usdt usage",
		s.service.CreateOfframpUSDTUsage,
		s.service.UpdateOfframpUSDTUsage,
		s.service.DeleteOfframpUSDTUsage,
	)
}

func (s *Server) handleOfframpReconciliations(w http.ResponseWriter, r *http.Request) {
	handleOfframpCRUD(w, r, "reconciliation",
		s.service.CreateOfframpReconciliation,
		s.service.UpdateOfframpReconciliation,
		s.service.DeleteOfframpReconciliation,
	)
}

func (s *Server) handleOfframpImport(w http.ResponseWriter, r *http.Request) {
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
