package api

import (
	"context"
	"net/http"
	"strings"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/config"
)

type Server struct {
	service               *app.Service
	uiDist                string
	mux                   *http.ServeMux
	allowedOrigins        []string
	trustForwardedHeaders bool
	adminToken            string
	verifyAPIToken        func(ctx context.Context, rawToken string) (int64, error)
}

func NewServerWithConfig(service *app.Service, cfg config.Config) *Server {
	s := &Server{
		service:               service,
		uiDist:                cfg.UIDist,
		mux:                   http.NewServeMux(),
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

	// Trips & trip expenses & settlement
	s.mux.HandleFunc("/api/v1/trips", s.handleTrips)
	s.mux.HandleFunc("/api/v1/trips/", s.handleTripRoute)

	// iOS Shortcuts unified ingest & trip mode control (accepts ADMIN_TOKEN or active api_tokens)
	s.mux.HandleFunc("/api/v1/ingest/transaction", s.handleIngestTransaction)
	s.mux.HandleFunc("/api/v1/ingest/trip", s.handleIngestTrip)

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
