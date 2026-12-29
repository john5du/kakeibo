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
	verifyAPIToken        func(ctx context.Context, rawToken string) (bool, error)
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

	s.mux.HandleFunc("/api/health", s.handleHealth)
	s.mux.HandleFunc("/api/v1/auth/verify", s.handleAuthVerify)
	s.mux.HandleFunc("/api/v1/settings", s.handleSettings)
	s.mux.HandleFunc("/api/v1/categories", s.handleCategories)
	s.mux.HandleFunc("/api/v1/accounts", s.handleAccounts)
	s.mux.HandleFunc("/", s.handleUI)

	return s
}

func (s *Server) Handler() http.Handler {
	return s.withCORS(withRequestLogging(s.withAuth(s.mux), s.trustForwardedHeaders))
}
