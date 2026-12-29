package api

import (
	"context"
	"crypto/subtle"
	"log"
	"net/http"
	"strings"
)

func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if isPublicAPIPath(r.Method, path) {
			next.ServeHTTP(w, r)
			return
		}
		if s.adminToken == "" {
			next.ServeHTTP(w, r)
			return
		}

		token, ok := bearerToken(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if s.matchesAdminToken(token) {
			next.ServeHTTP(w, r)
			return
		}
		if isIngestAPIPath(path) && s.matchesAPIToken(r.Context(), token) {
			next.ServeHTTP(w, r)
			return
		}

		writeError(w, http.StatusUnauthorized, "unauthorized")
	})
}

func isPublicAPIPath(method, path string) bool {
	return method == http.MethodGet && path == "/api/health"
}

func isIngestAPIPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/ingest/")
}

func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	if token == "" {
		return "", false
	}
	return token, true
}

func (s *Server) matchesAdminToken(token string) bool {
	if s.adminToken == "" {
		return true
	}
	if len(token) != len(s.adminToken) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.adminToken)) == 1
}

func (s *Server) matchesAPIToken(ctx context.Context, rawToken string) bool {
	if s.verifyAPIToken == nil {
		return false
	}
	valid, err := s.verifyAPIToken(ctx, rawToken)
	if err != nil {
		log.Printf("api token verification failed: %v", err)
		return false
	}
	return valid
}

func (s *Server) isAdminAuthorized(r *http.Request) bool {
	if s.adminToken == "" {
		return true
	}
	token, ok := bearerToken(r)
	if !ok {
		return false
	}
	return s.matchesAdminToken(token)
}
