package api

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	statusCode := http.StatusOK
	healthStatus := "ok"
	dbStatus := "ok"
	pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if s.service == nil {
		statusCode = http.StatusServiceUnavailable
		healthStatus = "unavailable"
		dbStatus = "unavailable"
	} else if err := s.service.Ping(pingCtx); err != nil {
		statusCode = http.StatusServiceUnavailable
		healthStatus = "unavailable"
		dbStatus = "unavailable"
	}

	payload := map[string]any{
		"status": healthStatus,
		"db":     dbStatus,
		"time":   time.Now().UTC(),
	}
	if s.service != nil && s.isAdminAuthorized(r) {
		info := s.service.VersionInfo()
		payload["version"] = info.Version
		payload["timezone"] = info.Timezone
	}

	writeJSON(w, statusCode, payload)
}

func (s *Server) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	payload := map[string]any{
		"authenticated": true,
		"authRequired":  s.adminToken != "",
	}
	if s.service != nil {
		info := s.service.VersionInfo()
		payload["version"] = info.Version
		payload["timezone"] = info.Timezone
		payload["databaseType"] = info.DatabaseType
	}
	writeJSON(w, http.StatusOK, payload)
}
