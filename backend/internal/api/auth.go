package api

import (
	"crypto/subtle"
	"log"
	"net/http"
	"strings"

	"kakeibo/backend/internal/domain"
)

func (s *Server) sourceForPath(path string) domain.OperationSource {
	if isIngestAPIPath(path) {
		return domain.OperationSourceShortcut
	}
	if path == "/api/v1/import/bundle" || path == "/api/v1/offramp/import" {
		return domain.OperationSourceImport
	}
	return domain.OperationSourceWeb
}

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

		remote := requestRemoteAddr(r, s.trustForwardedHeaders)
		if s.adminToken == "" {
			actor := domain.OperationActor{
				Source:     s.sourceForPath(path),
				RemoteAddr: remote,
			}
			if isIngestAPIPath(path) && s.verifyAPIToken != nil {
				if token, ok := bearerToken(r); ok {
					verified, err := s.verifyAPIToken(r.Context(), token)
					if err != nil {
						log.Printf("api token verification failed: %v", err)
					} else if verified.ID > 0 {
						id := verified.ID
						actor.APITokenID = &id
						actor.APITokenName = verified.Name
						actor.APITokenPrefix = verified.TokenPrefix
					}
				}
			}
			ctx := domain.WithOperationActor(r.Context(), actor)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		token, ok := bearerToken(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if s.matchesAdminToken(token) {
			actor := domain.OperationActor{
				Source:     s.sourceForPath(path),
				RemoteAddr: remote,
			}
			ctx := domain.WithOperationActor(r.Context(), actor)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if isIngestAPIPath(path) && s.verifyAPIToken != nil {
			verified, err := s.verifyAPIToken(r.Context(), token)
			if err != nil {
				log.Printf("api token verification failed: %v", err)
			} else if verified.ID > 0 {
				id := verified.ID
				actor := domain.OperationActor{
					Source:         domain.OperationSourceShortcut,
					APITokenID:     &id,
					APITokenName:   verified.Name,
					APITokenPrefix: verified.TokenPrefix,
					RemoteAddr:     remote,
				}
				ctx := domain.WithOperationActor(r.Context(), actor)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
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

// withIngestOnlyAuth protects the dedicated public ingest listener (INGEST_ADDR).
// Only explicit shortcut ingest endpoints are reachable; every other path (UI,
// health, admin API) returns 404 without leaking service existence, and only
// active revocable api_tokens are accepted (ADMIN_TOKEN is rejected).
func (s *Server) withIngestOnlyAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/ingest/transaction", "/api/v1/ingest/trip":
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
		case "/api/v1/ingest/options":
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
		default:
			writeError(w, http.StatusNotFound, "not found")
			return
		}

		token, ok := bearerToken(r)
		if !ok || s.verifyAPIToken == nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		verified, err := s.verifyAPIToken(r.Context(), token)
		if err != nil {
			log.Printf("ingest api token verification failed: %v", err)
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if verified.ID <= 0 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		id := verified.ID
		actor := domain.OperationActor{
			Source:         domain.OperationSourceShortcut,
			APITokenID:     &id,
			APITokenName:   verified.Name,
			APITokenPrefix: verified.TokenPrefix,
			RemoteAddr:     requestRemoteAddr(r, s.trustForwardedHeaders),
		}
		ctx := domain.WithOperationActor(r.Context(), actor)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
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
