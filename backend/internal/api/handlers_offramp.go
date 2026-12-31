package api

import (
	"context"
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

func (s *Server) handleOfframpWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ws, err := s.service.GetOfframpWorkspace(r.Context())
	writeResult(w, http.StatusOK, ws, err)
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
	writeResult(w, http.StatusOK, preview, err)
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
	writeResult(w, http.StatusOK, updated, err)
}

func (s *Server) handleOfframpChannels(w http.ResponseWriter, r *http.Request) {
	handleResourceWrites(w, r, "channel",
		s.service.CreateOfframpChannel,
		s.service.UpdateOfframpChannel,
		s.service.DeleteOfframpChannel,
	)
}

func (s *Server) handleOfframpCashbackRules(w http.ResponseWriter, r *http.Request) {
	handleResourceWrites(w, r, "cashback rule",
		s.service.CreateOfframpCashbackRule,
		s.service.UpdateOfframpCashbackRule,
		s.service.DeleteOfframpCashbackRule,
	)
}

func (s *Server) handleOfframpCostPeriods(w http.ResponseWriter, r *http.Request) {
	handleResourceWrites(w, r, "cost period",
		s.service.CreateOfframpCostPeriod,
		s.service.UpdateOfframpCostPeriod,
		s.service.DeleteOfframpCostPeriod,
	)
}

func (s *Server) handleOfframpBatches(w http.ResponseWriter, r *http.Request) {
	handleResourceWrites(w, r, "batch",
		s.service.CreateOfframpBatch,
		s.service.UpdateOfframpBatch,
		s.service.DeleteOfframpBatch,
	)
}

func handleOfframpBatchCreate[Req any, Resp any](
	w http.ResponseWriter,
	r *http.Request,
	createFn func(context.Context, Req) ([]Resp, error),
) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req Req
	if !decodeJSONBody(w, r, &req) {
		return
	}
	created, err := createFn(r.Context(), req)
	writeResult(w, http.StatusCreated, map[string]any{"items": created}, err)
}

func (s *Server) handleOfframpHKDUsagesBatch(w http.ResponseWriter, r *http.Request) {
	handleOfframpBatchCreate(w, r, s.service.BatchCreateOfframpHKDUsages)
}

func (s *Server) handleOfframpHKDUsages(w http.ResponseWriter, r *http.Request) {
	handleResourceWrites(w, r, "hkd usage",
		s.service.CreateOfframpHKDUsage,
		s.service.UpdateOfframpHKDUsage,
		s.service.DeleteOfframpHKDUsage,
	)
}

func (s *Server) handleOfframpUSDTUsagesBatch(w http.ResponseWriter, r *http.Request) {
	handleOfframpBatchCreate(w, r, s.service.BatchCreateOfframpUSDTUsages)
}

func (s *Server) handleOfframpUSDTUsages(w http.ResponseWriter, r *http.Request) {
	handleResourceWrites(w, r, "usdt usage",
		s.service.CreateOfframpUSDTUsage,
		s.service.UpdateOfframpUSDTUsage,
		s.service.DeleteOfframpUSDTUsage,
	)
}

func (s *Server) handleOfframpReconciliations(w http.ResponseWriter, r *http.Request) {
	handleResourceWrites(w, r, "reconciliation",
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
	writeResult(w, http.StatusOK, res, err)
}
