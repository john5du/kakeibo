package api

import (
	"context"
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/config"
	"kakeibo/backend/internal/domain"
)

type Server struct {
	service               *app.Service
	uiDist                string
	mux                   *http.ServeMux
	ingestMux             *http.ServeMux
	ingestMethods         map[string]string
	allowedOrigins        []string
	trustForwardedHeaders bool
	adminToken            string
	verifyAPIToken        func(ctx context.Context, rawToken string) (domain.VerifiedAPIToken, error)
}

type ingestRoute struct {
	method  string
	path    string
	handler http.HandlerFunc
}

func (s *Server) requireService(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.service == nil {
			writeError(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		next(w, r)
	}
}

func NewServerWithConfig(service *app.Service, cfg config.Config) *Server {
	s := &Server{
		service:               service,
		uiDist:                cfg.UIDist,
		mux:                   http.NewServeMux(),
		ingestMux:             http.NewServeMux(),
		ingestMethods:         make(map[string]string, 3),
		allowedOrigins:        normalizeAllowedOrigins(cfg.CORSAllowedOrigins),
		trustForwardedHeaders: cfg.TrustForwardedHeaders,
		adminToken:            strings.TrimSpace(cfg.AdminToken),
	}
	if service != nil {
		s.verifyAPIToken = service.VerifyAPIToken
	}

	// Health & Auth
	s.mux.HandleFunc("/api/health", s.handleHealth)
	s.mux.HandleFunc("/api/v1/auth/verify", s.handleAuthVerify)

	// Analytics
	s.mux.HandleFunc("/api/v1/analytics/yearly", s.requireService(s.handleAnalyticsYearly))
	s.mux.HandleFunc("/api/v1/analytics/monthly", s.requireService(s.handleAnalyticsMonthly))

	// Main ledger transactions
	s.mux.HandleFunc("/api/v1/transactions", s.requireService(s.handleTransactions))
	s.mux.HandleFunc("/api/v1/transactions/note-suggestions", s.requireService(s.handleTransactionNoteSuggestions))
	s.mux.HandleFunc("/api/v1/transactions/{id}", s.requireService(s.handleTransactionByID))
	s.mux.HandleFunc("/api/v1/recurring-rules", s.requireService(s.handleRecurringRules))
	s.mux.HandleFunc("/api/v1/recurring-rules/{id}", s.requireService(s.handleRecurringRules))

	// Trips & trip expenses & settlement
	s.mux.HandleFunc("/api/v1/trips", s.requireService(s.handleTrips))
	s.mux.HandleFunc("/api/v1/trips/{id}", s.requireService(s.handleTripItem))
	s.mux.HandleFunc("/api/v1/trips/{id}/expenses", s.requireService(s.handleTripExpenses))
	s.mux.HandleFunc("/api/v1/trips/{id}/expenses/{expenseId}", s.requireService(s.handleTripExpenseByID))
	s.mux.HandleFunc("/api/v1/trips/{id}/settle", s.requireService(s.handleTripSettle))
	s.mux.HandleFunc("/api/v1/trips/{id}/unsettle", s.requireService(s.handleTripUnsettle))

	// Offramp / Cost Pool & FX Allocation module
	s.mux.HandleFunc("/api/v1/offramp/workspace", s.requireService(s.handleOfframpWorkspace))
	s.mux.HandleFunc("/api/v1/offramp/ledger-sync", s.requireService(s.handleOfframpLedgerSync))
	s.mux.HandleFunc("/api/v1/offramp/settings", s.requireService(s.handleOfframpSettings))
	s.mux.HandleFunc("/api/v1/offramp/channels", s.requireService(s.handleOfframpChannels))
	s.mux.HandleFunc("/api/v1/offramp/channels/{id}", s.requireService(s.handleOfframpChannels))
	s.mux.HandleFunc("/api/v1/offramp/cashback-rules", s.requireService(s.handleOfframpCashbackRules))
	s.mux.HandleFunc("/api/v1/offramp/cashback-rules/{id}", s.requireService(s.handleOfframpCashbackRules))
	s.mux.HandleFunc("/api/v1/offramp/cost-periods", s.requireService(s.handleOfframpCostPeriods))
	s.mux.HandleFunc("/api/v1/offramp/cost-periods/{id}", s.requireService(s.handleOfframpCostPeriods))
	s.mux.HandleFunc("/api/v1/offramp/batches", s.requireService(s.handleOfframpBatches))
	s.mux.HandleFunc("/api/v1/offramp/batches/{id}", s.requireService(s.handleOfframpBatches))
	s.mux.HandleFunc("/api/v1/offramp/hkd-usages", s.requireService(s.handleOfframpHKDUsages))
	s.mux.HandleFunc("/api/v1/offramp/hkd-usages/batch", s.requireService(s.handleOfframpHKDUsagesBatch))
	s.mux.HandleFunc("/api/v1/offramp/hkd-usages/{id}", s.requireService(s.handleOfframpHKDUsages))
	s.mux.HandleFunc("/api/v1/offramp/usdt-usages", s.requireService(s.handleOfframpUSDTUsages))
	s.mux.HandleFunc("/api/v1/offramp/usdt-usages/batch", s.requireService(s.handleOfframpUSDTUsagesBatch))
	s.mux.HandleFunc("/api/v1/offramp/usdt-usages/{id}", s.requireService(s.handleOfframpUSDTUsages))
	s.mux.HandleFunc("/api/v1/offramp/reconciliations", s.requireService(s.handleOfframpReconciliations))
	s.mux.HandleFunc("/api/v1/offramp/reconciliations/{id}", s.requireService(s.handleOfframpReconciliations))
	s.mux.HandleFunc("/api/v1/offramp/import", s.requireService(s.handleOfframpImport))

	// Single source of truth for iOS Shortcuts ingest endpoints (main mux & isolated INGEST_ADDR mux).
	ingestRoutes := []ingestRoute{
		{method: http.MethodGet, path: "/api/v1/ingest/options", handler: s.requireService(s.handleIngestOptions)},
		{method: http.MethodPost, path: "/api/v1/ingest/transaction", handler: s.requireService(s.handleIngestTransaction)},
		{method: http.MethodPost, path: "/api/v1/ingest/trip", handler: s.requireService(s.handleIngestTrip)},
	}
	for _, rt := range ingestRoutes {
		s.ingestMethods[rt.path] = rt.method
		s.mux.HandleFunc(rt.path, rt.handler)
		s.ingestMux.HandleFunc(rt.path, rt.handler)
	}

	// Metadata & Config
	s.mux.HandleFunc("/api/v1/categories", s.requireService(s.handleCategories))
	s.mux.HandleFunc("/api/v1/categories/reorder", s.requireService(s.handleCategoriesReorder))
	s.mux.HandleFunc("/api/v1/categories/{id}", s.requireService(s.handleCategoryByID))
	s.mux.HandleFunc("/api/v1/accounts", s.requireService(s.handleAccounts))
	s.mux.HandleFunc("/api/v1/accounts/reorder", s.requireService(s.handleAccountsReorder))
	s.mux.HandleFunc("/api/v1/accounts/{id}", s.requireService(s.handleAccountByID))
	s.mux.HandleFunc("/api/v1/settings", s.requireService(s.handleSettings))
	s.mux.HandleFunc("/api/v1/tokens", s.requireService(s.handleTokens))
	s.mux.HandleFunc("/api/v1/tokens/{id}", s.requireService(s.handleTokenDelete))
	s.mux.HandleFunc("/api/v1/tokens/{id}/revoke", s.requireService(s.handleTokenRevoke))
	s.mux.HandleFunc("/api/v1/operation-logs", s.requireService(s.handleOperationLogs))

	// Bulk Import & Export
	s.mux.HandleFunc("/api/v1/import/bundle", s.requireService(s.handleImportBundle))
	s.mux.HandleFunc("/api/v1/export/csv", s.requireService(s.handleExportCSV))
	s.mux.HandleFunc("/api/v1/export/json", s.requireService(s.handleExportJSON))

	// Static SPA fallback
	s.mux.HandleFunc("/", s.handleUI)

	return s
}

func (s *Server) Handler() http.Handler {
	return s.withCORS(withRequestLogging(s.withAuth(s.mux), s.trustForwardedHeaders))
}

// IngestHandler returns an isolated HTTP handler for INGEST_ADDR that exposes
// ONLY the Shortcuts ingest endpoints authenticated by revocable api_tokens.
func (s *Server) IngestHandler() http.Handler {
	return withRequestLogging(s.withIngestOnlyAuth(s.ingestMux), s.trustForwardedHeaders)
}
