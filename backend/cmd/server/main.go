package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kakeibo/backend/internal/api"
	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/config"
	"kakeibo/backend/internal/version"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("invalid config: %v", err)
	}
	time.Local = cfg.EffectiveLocation()

	service, err := app.NewService(cfg)
	if err != nil {
		log.Fatalf("failed to init service: %v", err)
	}
	defer func() {
		if err := service.Close(); err != nil {
			log.Printf("failed to close service: %v", err)
		}
	}()

	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              cfg.ServerAddr,
		Handler:           api.NewServerWithConfig(service, cfg).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	log.Printf("kakeibo server listening on %s", cfg.ServerAddr)
	log.Printf("version: %s", version.Value)
	log.Printf("timezone: %s", cfg.Timezone)
	log.Printf("database: postgres (%s)", config.RedactDatabaseURL(cfg.DatabaseURL))
	log.Printf("ui dist: %s", cfg.UIDist)
	if cfg.AdminTokenIsDefault {
		log.Printf("admin auth: using insecure default token (ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN) — set ADMIN_TOKEN to a strong secret")
	} else {
		log.Printf("admin auth: enabled (token from ADMIN_TOKEN)")
	}

	serverErr := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	select {
	case <-rootCtx.Done():
		log.Printf("shutdown signal received, draining in-flight requests")
	case err := <-serverErr:
		if err != nil {
			log.Fatalf("server stopped: %v", err)
		}
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	if err := <-serverErr; err != nil {
		log.Printf("server exited with error: %v", err)
	}
}
