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
	allowedOrigins        []string
	trustForwardedHeaders bool
	adminToken            string
	verifyAPIToken        func(ctx context.Context, rawToken string) (domain.VerifiedAPIToken, error)
}

func NewServerWithConfig(service *app.Service, cfg config.Config) *Server {
	s := &Server{
		service:               service,
		uiDist:                cfg.UIDist,
		mux:                   http.NewServeMux(),
		ingestMux:             http.NewServeMux(),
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
	s.mux.HandleFunc("/api/v1/analytics/yearly", s.handleAnalyticsYearly)
	s.mux.HandleFunc("/api/v1/analytics/monthly", s.handleAnalyticsMonthly)

	// Main ledger transactions
	s.mux.HandleFunc("/api/v1/transactions", s.handleTransactions)
	s.mux.HandleFunc("/api/v1/transactions/note-suggestions", s.handleTransactionNoteSuggestions)
	s.mux.HandleFunc("/api/v1/transactions/", s.handleTransactionByID)
	s.mux.HandleFunc("/api/v1/recurring-rules", s.handleRecurringRules)
	s.mux.HandleFunc("/api/v1/recurring-rules/{id}", s.handleRecurringRules)

	// Trips & trip expenses & settlement
	s.mux.HandleFunc("/api/v1/trips", s.handleTrips)
	s.mux.HandleFunc("/api/v1/trips/", s.handleTripRoute)

	// Offramp / Cost Pool & FX Allocation module
	s.mux.HandleFunc("/api/v1/offramp/workspace", s.handleOfframpWorkspace)
	s.mux.HandleFunc("/api/v1/offramp/ledger-sync", s.handleOfframpLedgerSync)
	s.mux.HandleFunc("/api/v1/offramp/settings", s.handleOfframpSettings)
	s.mux.HandleFunc("/api/v1/offramp/channels", s.handleOfframpChannels)
	s.mux.HandleFunc("/api/v1/offramp/channels/{id}", s.handleOfframpChannels)
	s.mux.HandleFunc("/api/v1/offramp/cashback-rules", s.handleOfframpCashbackRules)
	s.mux.HandleFunc("/api/v1/offramp/cashback-rules/{id}", s.handleOfframpCashbackRules)
	s.mux.HandleFunc("/api/v1/offramp/cost-periods", s.handleOfframpCostPeriods)
	s.mux.HandleFunc("/api/v1/offramp/cost-periods/{id}", s.handleOfframpCostPeriods)
	s.mux.HandleFunc("/api/v1/offramp/batches", s.handleOfframpBatches)
	s.mux.HandleFunc("/api/v1/offramp/batches/{id}", s.handleOfframpBatches)
	s.mux.HandleFunc("/api/v1/offramp/hkd-usages", s.handleOfframpHKDUsages)
	s.mux.HandleFunc("/api/v1/offramp/hkd-usages/{id}", s.handleOfframpHKDUsages)
	s.mux.HandleFunc("/api/v1/offramp/usdt-usages", s.handleOfframpUSDTUsages)
	s.mux.HandleFunc("/api/v1/offramp/usdt-usages/{id}", s.handleOfframpUSDTUsages)
	s.mux.HandleFunc("/api/v1/offramp/reconciliations", s.handleOfframpReconciliations)
	s.mux.HandleFunc("/api/v1/offramp/reconciliations/{id}", s.handleOfframpReconciliations)
	s.mux.HandleFunc("/api/v1/offramp/import", s.handleOfframpImport)

	// iOS Shortcuts unified ingest, options & trip mode control (accepts ADMIN_TOKEN or active api_tokens)
	s.mux.HandleFunc("/api/v1/ingest/options", s.handleIngestOptions)
	s.mux.HandleFunc("/api/v1/ingest/transaction", s.handleIngestTransaction)
	s.mux.HandleFunc("/api/v1/ingest/trip", s.handleIngestTrip)

	// Dedicated ingest-only mux for optional INGEST_ADDR listener (no UI, no admin API, API token only)
	s.ingestMux.HandleFunc("/api/v1/ingest/options", s.handleIngestOptions)
	s.ingestMux.HandleFunc("/api/v1/ingest/transaction", s.handleIngestTransaction)
	s.ingestMux.HandleFunc("/api/v1/ingest/trip", s.handleIngestTrip)

	// Metadata & Config
	s.mux.HandleFunc("/api/v1/categories", s.handleCategories)
	s.mux.HandleFunc("/api/v1/categories/reorder", s.handleCategoriesReorder)
	s.mux.HandleFunc("/api/v1/categories/", s.handleCategoryByID)
	s.mux.HandleFunc("/api/v1/accounts", s.handleAccounts)
	s.mux.HandleFunc("/api/v1/accounts/reorder", s.handleAccountsReorder)
	s.mux.HandleFunc("/api/v1/accounts/", s.handleAccountByID)
	s.mux.HandleFunc("/api/v1/settings", s.handleSettings)
	s.mux.HandleFunc("/api/v1/tokens", s.handleTokens)
	s.mux.HandleFunc("/api/v1/tokens/", s.handleTokenByID)
	s.mux.HandleFunc("/api/v1/operation-logs", s.handleOperationLogs)

	// Bulk Import & Export
	s.mux.HandleFunc("/api/v1/import/bundle", s.handleImportBundle)
	s.mux.HandleFunc("/api/v1/export/csv", s.handleExportCSV)
	s.mux.HandleFunc("/api/v1/export/json", s.handleExportJSON)

	// Static SPA fallback
	s.mux.HandleFunc("/", s.handleUI)

	return s
}

func (s *Server) Handler() http.Handler {
	return s.withCORS(withRequestLogging(s.withAuth(s.mux), s.trustForwardedHeaders))
}

// IngestHandler returns an isolated HTTP handler for INGEST_ADDR that exposes
// ONLY the Shortcuts ingest POST endpoints authenticated by revocable api_tokens.
func (s *Server) IngestHandler() http.Handler {
	return withRequestLogging(s.withIngestOnlyAuth(s.ingestMux), s.trustForwardedHeaders)
}
