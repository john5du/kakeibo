package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kakeibo/backend/internal/config"
	"kakeibo/backend/internal/domain"
)

func TestHealthPublicAndAuthGuard(t *testing.T) {
	uiDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(uiDir, "index.html"), []byte("<!doctype html><html><body>kakeibo</body></html>"), 0o644); err != nil {
		t.Fatalf("write index.html: %v", err)
	}

	srv := NewServerWithConfig(nil, config.Config{
		UIDist:             uiDir,
		AdminToken:         "secret-admin-token",
		CORSAllowedOrigins: []string{"http://localhost:3310"},
	})
	srv.verifyAPIToken = func(_ context.Context, rawToken string) (domain.VerifiedAPIToken, error) {
		if rawToken == "kb_shortcut_token" {
			return domain.VerifiedAPIToken{ID: 1, Name: "iPhone", TokenPrefix: "kb_shortcut"}, nil
		}
		return domain.VerifiedAPIToken{}, nil
	}
	srv.mux.HandleFunc("/api/v1/ingest/ping", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ingested": true})
	})

	h := srv.Handler()

	t.Run("GET /api/health is public and returns 503 without DB", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when service is nil, got %d", rec.Code)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode health json: %v", err)
		}
		if payload["db"] != "unavailable" {
			t.Fatalf("expected db=unavailable, got %v", payload["db"])
		}
	})

	t.Run("GET /api/v1/auth/verify rejects missing or wrong token", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/verify", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token, got %d", rec.Code)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/verify", nil)
		req.Header.Set("Authorization", "Bearer kb_shortcut_token")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 when using write-only shortcut token on admin route, got %d", rec.Code)
		}
	})

	t.Run("GET /api/v1/auth/verify accepts ADMIN_TOKEN", func(t *testing.T) {
		t.Setenv("APP_ENV", "")
		t.Setenv("ENV", "")

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/verify", nil)
		req.Header.Set("Authorization", "Bearer secret-admin-token")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 with admin token, got %d (%s)", rec.Code, rec.Body.String())
		}
		var devPayload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &devPayload); err != nil {
			t.Fatalf("decode auth verify json: %v", err)
		}
		if devPayload["environment"] != "development" {
			t.Fatalf("expected environment=development, got %v", devPayload["environment"])
		}

		t.Setenv("APP_ENV", "production")
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/verify", nil)
		req.Header.Set("Authorization", "Bearer secret-admin-token")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 with admin token in production, got %d (%s)", rec.Code, rec.Body.String())
		}
		var prodPayload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &prodPayload); err != nil {
			t.Fatalf("decode auth verify json (prod): %v", err)
		}
		if prodPayload["environment"] != "production" {
			t.Fatalf("expected environment=production, got %v", prodPayload["environment"])
		}
	})

	t.Run("ingest endpoint accepts both shortcut API token and ADMIN_TOKEN", func(t *testing.T) {
		for _, tok := range []string{"kb_shortcut_token", "secret-admin-token"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/ping", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for ingest with token %q, got %d", tok, rec.Code)
			}
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/ping", nil)
		req.Header.Set("Authorization", "Bearer invalid-token")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for ingest with invalid token, got %d", rec.Code)
		}
	})

	t.Run("SPA static fallback is public and unknown /api/* returns 404", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/trips/123", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "kakeibo") {
			t.Fatalf("expected SPA index.html fallback, got %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/v1/nonexistent", nil)
		req.Header.Set("Authorization", "Bearer secret-admin-token")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for unknown /api route, got %d", rec.Code)
		}
	})

	t.Run("CORS enforces allowed origins", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/verify", nil)
		req.Header.Set("Origin", "http://localhost:3310")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 for allowed origin preflight, got %d", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3310" {
			t.Fatalf("unexpected ACAO header: %q", got)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/v1/ingest/ping", nil)
		req.Header.Set("Origin", "https://evil.example.com")
		req.Header.Set("Authorization", "Bearer secret-admin-token")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for disallowed origin, got %d", rec.Code)
		}
	})

	t.Run("static signed shortcut files are public with friendly download headers", func(t *testing.T) {
		shortcutDir := filepath.Join(uiDir, "shortcuts")
		if err := os.MkdirAll(shortcutDir, 0o755); err != nil {
			t.Fatalf("mkdir shortcuts: %v", err)
		}
		if err := os.WriteFile(filepath.Join(shortcutDir, "kakeibo-auto-record.shortcut"), []byte("AEA1-test"), 0o644); err != nil {
			t.Fatalf("write shortcut fixture: %v", err)
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/shortcuts/kakeibo-auto-record.shortcut", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 serving shortcut file, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/octet-stream" {
			t.Fatalf("unexpected Content-Type: %q", got)
		}
		if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "Kakeibo-Auto-Record.shortcut") || !strings.Contains(got, "filename*=UTF-8''") {
			t.Fatalf("unexpected Content-Disposition: %q", got)
		}
	})

	t.Run("PWA manifest, service worker, HTML shell, and hashed assets return expected headers", func(t *testing.T) {
		assetsDir := filepath.Join(uiDir, "assets")
		if err := os.MkdirAll(assetsDir, 0o755); err != nil {
			t.Fatalf("mkdir assets: %v", err)
		}
		if err := os.WriteFile(filepath.Join(uiDir, "manifest.webmanifest"), []byte(`{"name":"家计簿"}`), 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		if err := os.WriteFile(filepath.Join(uiDir, "sw.js"), []byte(`self.addEventListener("install", () => {});`), 0o644); err != nil {
			t.Fatalf("write sw.js: %v", err)
		}
		if err := os.WriteFile(filepath.Join(assetsDir, "app-1234abcd.js"), []byte(`console.log("ok");`), 0o644); err != nil {
			t.Fatalf("write asset: %v", err)
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 serving manifest.webmanifest, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/manifest+json; charset=utf-8" {
			t.Fatalf("unexpected manifest Content-Type: %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("unexpected manifest Cache-Control: %q", got)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/sw.js", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 serving sw.js, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/javascript; charset=utf-8" {
			t.Fatalf("unexpected sw.js Content-Type: %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache, no-store, must-revalidate" {
			t.Fatalf("unexpected sw.js Cache-Control: %q", got)
		}
		if got := rec.Header().Get("Service-Worker-Allowed"); got != "/" {
			t.Fatalf("unexpected Service-Worker-Allowed: %q", got)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/assets/app-1234abcd.js", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 serving hashed asset, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Fatalf("unexpected asset Cache-Control: %q", got)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/yearly", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 serving SPA fallback, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("unexpected SPA fallback Cache-Control: %q", got)
		}
	})

	t.Run("IngestHandler hides UI/admin/health and rejects ADMIN_TOKEN", func(t *testing.T) {
		ih := srv.IngestHandler()

		// Non-ingest paths always return 404 regardless of credentials.
		for _, tc := range []struct {
			method string
			path   string
			token  string
		}{
			{http.MethodGet, "/", ""},
			{http.MethodGet, "/index.html", ""},
			{http.MethodGet, "/manifest.webmanifest", ""},
			{http.MethodGet, "/sw.js", ""},
			{http.MethodGet, "/shortcuts/kakeibo-auto-record.shortcut", ""},
			{http.MethodGet, "/api/health", ""},
			{http.MethodGet, "/api/v1/auth/verify", "secret-admin-token"},
			{http.MethodGet, "/api/v1/transactions", "secret-admin-token"},
			{http.MethodGet, "/api/v1/transactions", "kb_shortcut_token"},
			{http.MethodPost, "/api/v1/trips", "secret-admin-token"},
		} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			ih.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("expected 404 for %s %s on ingest listener, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
			}
		}

		// Wrong HTTP methods on ingest routes return 405.
		for _, tc := range []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/api/v1/ingest/transaction"},
			{http.MethodGet, "/api/v1/ingest/trip"},
			{http.MethodPost, "/api/v1/ingest/options"},
		} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer kb_shortcut_token")
			ih.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("expected 405 for %s %s on ingest listener, got %d", tc.method, tc.path, rec.Code)
			}
		}

		// ADMIN_TOKEN and invalid/missing tokens are rejected with 401 on ingest listener.
		for _, tok := range []string{"", "secret-admin-token", "invalid-token"} {
			for _, tc := range []struct {
				method string
				path   string
			}{
				{http.MethodGet, "/api/v1/ingest/options"},
				{http.MethodPost, "/api/v1/ingest/transaction"},
				{http.MethodPost, "/api/v1/ingest/trip"},
			} {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(tc.method, tc.path, nil)
				if tok != "" {
					req.Header.Set("Authorization", "Bearer "+tok)
				}
				ih.ServeHTTP(rec, req)
				if rec.Code != http.StatusUnauthorized {
					t.Fatalf("expected 401 for %s %s with token %q on ingest listener, got %d", tc.method, tc.path, tok, rec.Code)
				}
			}
		}

		// Valid API token passes auth and reaches handler (503 because nil service in unit test).
		for _, tc := range []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/api/v1/ingest/options"},
			{http.MethodPost, "/api/v1/ingest/transaction"},
			{http.MethodPost, "/api/v1/ingest/trip"},
		} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer kb_shortcut_token")
			ih.ServeHTTP(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected valid API token to reach handler (503 with nil service) for %s %s, got %d", tc.method, tc.path, rec.Code)
			}
		}
	})
}
