package api

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (s *Server) handleUI(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "route not found")
		return
	}

	info, err := os.Stat(s.uiDist)
	if err != nil || !info.IsDir() {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("frontend is not built yet. Run `bun install && bun run build` in frontend/"))
		return
	}

	cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	filePath := filepath.Join(s.uiDist, filepath.FromSlash(cleanPath))
	if !withinDir(s.uiDist, filePath) {
		writeError(w, http.StatusForbidden, "invalid path")
		return
	}
	if existsFile(filePath) {
		setStaticAssetHeaders(w, cleanPath)
		setShortcutDownloadHeaders(w, cleanPath)
		http.ServeFile(w, r, filePath)
		return
	}

	indexPath := filepath.Join(s.uiDist, "index.html")
	if existsFile(indexPath) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, indexPath)
		return
	}

	http.NotFound(w, r)
}

func setStaticAssetHeaders(w http.ResponseWriter, cleanPath string) {
	lower := strings.ToLower(cleanPath)
	switch {
	case lower == "sw.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Service-Worker-Allowed", "/")
	case strings.HasSuffix(lower, ".webmanifest"):
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
	case lower == "index.html":
		w.Header().Set("Cache-Control", "no-cache")
	case strings.HasPrefix(cleanPath, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
}

func setShortcutDownloadHeaders(w http.ResponseWriter, cleanPath string) {
	if !strings.HasSuffix(strings.ToLower(cleanPath), ".shortcut") {
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-cache")
	switch cleanPath {
	case "shortcuts/kakeibo-auto-record.shortcut":
		w.Header().Set("Content-Disposition", `attachment; filename="Kakeibo-Auto-Record.shortcut"; filename*=UTF-8''Kakeibo%E8%87%AA%E5%8A%A8%E8%AE%B0%E8%B4%A6.shortcut`)
	case "shortcuts/kakeibo-trip-control.shortcut":
		w.Header().Set("Content-Disposition", `attachment; filename="Kakeibo-Trip-Control.shortcut"; filename*=UTF-8''Kakeibo%E6%97%85%E8%A1%8C%E6%A8%A1%E5%BC%8F%E6%8E%A7%E5%88%B6.shortcut`)
	}
}
