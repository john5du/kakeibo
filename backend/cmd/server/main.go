package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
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

type listenerServer struct {
	name     string
	listener net.Listener
	server   *http.Server
}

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

	apiServer := api.NewServerWithConfig(service, cfg)

	mainLn, err := net.Listen("tcp", cfg.ServerAddr)
	if err != nil {
		log.Fatalf("failed to listen on SERVER_ADDR %s: %v", cfg.ServerAddr, err)
	}
	servers := []listenerServer{
		{
			name:     "main",
			listener: mainLn,
			server: &http.Server{
				Addr:              cfg.ServerAddr,
				Handler:           apiServer.Handler(),
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       30 * time.Second,
				WriteTimeout:      60 * time.Second,
				IdleTimeout:       120 * time.Second,
			},
		},
	}

	if cfg.IngestAddr != "" {
		ingestLn, err := net.Listen("tcp", cfg.IngestAddr)
		if err != nil {
			_ = mainLn.Close()
			log.Fatalf("failed to listen on INGEST_ADDR %s: %v", cfg.IngestAddr, err)
		}
		servers = append(servers, listenerServer{
			name:     "ingest",
			listener: ingestLn,
			server: &http.Server{
				Addr:              cfg.IngestAddr,
				Handler:           apiServer.IngestHandler(),
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       15 * time.Second,
				WriteTimeout:      30 * time.Second,
				IdleTimeout:       60 * time.Second,
			},
		})
	}

	log.Printf("kakeibo server listening on %s", cfg.ServerAddr)
	if cfg.IngestAddr != "" {
		log.Printf("kakeibo ingest-only server listening on %s (API token only; UI/admin disabled)", cfg.IngestAddr)
	}
	log.Printf("version: %s", version.Value)
	log.Printf("timezone: %s", cfg.Timezone)
	log.Printf("database: postgres (%s)", config.RedactDatabaseURL(cfg.DatabaseURL))
	log.Printf("ui dist: %s", cfg.UIDist)
	if cfg.AdminTokenIsDefault {
		log.Printf("admin auth: using insecure default token (ALLOW_INSECURE_DEFAULT_ADMIN_TOKEN) — set ADMIN_TOKEN to a strong secret")
	} else {
		log.Printf("admin auth: enabled (token from ADMIN_TOKEN)")
	}

	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		service.RunRecurringScheduler(rootCtx)
	}()

	serverErr := make(chan error, len(servers))
	for _, s := range servers {
		srv := s
		go func() {
			if err := srv.server.Serve(srv.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErr <- fmt.Errorf("%s server (%s): %w", srv.name, srv.server.Addr, err)
				return
			}
			serverErr <- nil
		}()
	}

	var firstErr error
	pending := len(servers)
	select {
	case <-rootCtx.Done():
		log.Printf("shutdown signal received, draining in-flight requests")
	case err := <-serverErr:
		pending--
		if err != nil {
			firstErr = err
			log.Printf("server stopped unexpectedly: %v; shutting down remaining listeners", err)
		}
	}

	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range servers {
		if err := s.server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown failed for %s server: %v", s.name, err)
		}
	}
	for range pending {
		if err := <-serverErr; err != nil && firstErr == nil {
			firstErr = err
		}
	}
	<-schedulerDone
	if firstErr != nil {
		log.Fatalf("server exited with error: %v", firstErr)
	}
}
