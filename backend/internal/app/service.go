package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"kakeibo/backend/internal/config"
	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
	"kakeibo/backend/internal/version"
)

type Service struct {
	cfg   config.Config
	store *store.Store
}

func NewService(cfg config.Config) (*Service, error) {
	st, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	return NewServiceWithStore(cfg, st), nil
}

func NewServiceWithStore(cfg config.Config, st *store.Store) *Service {
	return &Service{
		cfg:   cfg,
		store: st,
	}
}

func (s *Service) Close() error {
	if s == nil || s.store == nil {
		return nil
	}
	return s.store.Close()
}

func (s *Service) Ping(ctx context.Context) error {
	if s == nil || s.store == nil {
		return errors.New("database not initialized")
	}
	return s.store.Ping(ctx)
}

func (s *Service) VersionInfo() domain.VersionInfo {
	dbType := "postgres"
	if s != nil && s.store != nil {
		dbType = s.store.DatabaseType()
	}
	tz := config.DefaultTimezone
	if s != nil && strings.TrimSpace(s.cfg.Timezone) != "" {
		tz = s.cfg.Timezone
	}
	return domain.VersionInfo{
		Version:      version.Value,
		Timezone:     tz,
		DatabaseType: dbType,
	}
}

// VerifyAPIToken hashes a raw shortcut API token with SHA-256 and checks it
// against active rows in api_tokens.
func (s *Service) VerifyAPIToken(ctx context.Context, rawToken string) (bool, error) {
	if s == nil || s.store == nil {
		return false, nil
	}
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return false, nil
	}
	sum := sha256.Sum256([]byte(trimmed))
	hash := hex.EncodeToString(sum[:])
	return s.store.VerifyAndTouchAPITokenHash(ctx, hash)
}

func (s *Service) GetSettings(ctx context.Context) (domain.LedgerSettings, error) {
	if s == nil || s.store == nil {
		return domain.LedgerSettings{}, errors.New("store not initialized")
	}
	return s.store.GetSettings(ctx)
}

func (s *Service) ListCategories(ctx context.Context, direction string, includeInactive bool) ([]domain.Category, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("store not initialized")
	}
	dir := strings.TrimSpace(strings.ToLower(direction))
	if dir != "" && dir != string(domain.DirectionExpense) && dir != string(domain.DirectionIncome) {
		return nil, domain.ErrBadRequest
	}
	return s.store.ListCategories(ctx, dir, includeInactive)
}

func (s *Service) ListAccounts(ctx context.Context, includeInactive bool) ([]domain.Account, error) {
	if s == nil || s.store == nil {
		return nil, errors.New("store not initialized")
	}
	return s.store.ListAccounts(ctx, includeInactive)
}
