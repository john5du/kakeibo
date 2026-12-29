package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"kakeibo/backend/internal/config"
	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
	"kakeibo/backend/internal/version"
)

type Service struct {
	cfg   config.Config
	store *store.Store
	nowFn func() time.Time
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
		nowFn: time.Now,
	}
}

// SetClock overrides the clock (used in tests for deterministic time boundaries).
func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.nowFn = fn
	}
}

func (s *Service) Now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn().In(s.Location())
	}
	return time.Now().In(s.Location())
}

func (s *Service) Location() *time.Location {
	if s == nil {
		return time.UTC
	}
	return s.cfg.EffectiveLocation()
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

func (s *Service) requireStore() error {
	if s == nil || s.store == nil {
		return errors.New("store not initialized")
	}
	return nil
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

// --- Settings ---

func (s *Service) GetSettings(ctx context.Context) (domain.LedgerSettings, error) {
	if err := s.requireStore(); err != nil {
		return domain.LedgerSettings{}, err
	}
	return s.store.GetSettings(ctx)
}

type UpdateSettingsRequest struct {
	BookName              string `json:"bookName"`
	TrackingStartDate     string `json:"trackingStartDate"`
	BaseCurrency          string `json:"baseCurrency"`
	DefaultTripCategoryID *int64 `json:"defaultTripCategoryId"`
}

func (s *Service) UpdateSettings(ctx context.Context, req UpdateSettingsRequest) (domain.LedgerSettings, error) {
	if err := s.requireStore(); err != nil {
		return domain.LedgerSettings{}, err
	}
	current, err := s.store.GetSettings(ctx)
	if err != nil {
		return domain.LedgerSettings{}, err
	}

	bookName := domain.CleanText(req.BookName)
	if bookName == "" {
		bookName = current.BookName
	}
	trackingDate := domain.CleanText(req.TrackingStartDate)
	if trackingDate == "" {
		trackingDate = current.TrackingStartDate
	}
	if _, err := time.Parse("2006-01-02", trackingDate); err != nil {
		return domain.LedgerSettings{}, fmt.Errorf("%w: trackingStartDate 必须为 YYYY-MM-DD 格式", domain.ErrBadRequest)
	}

	baseCurrency := strings.ToUpper(domain.CleanText(req.BaseCurrency))
	if baseCurrency == "" {
		baseCurrency = current.BaseCurrency
	}

	tripCatID := req.DefaultTripCategoryID
	if tripCatID != nil {
		cat, err := s.store.GetCategoryByID(ctx, *tripCatID)
		if err != nil {
			return domain.LedgerSettings{}, fmt.Errorf("%w: 默认旅行结账分类不存在", domain.ErrBadRequest)
		}
		if cat.Direction != domain.DirectionExpense {
			return domain.LedgerSettings{}, fmt.Errorf("%w: 默认旅行结账分类必须为支出分类", domain.ErrBadRequest)
		}
	}

	return s.store.UpdateSettings(ctx, store.UpdateSettingsInput{
		BookName:              bookName,
		TrackingStartDate:     trackingDate,
		BaseCurrency:          baseCurrency,
		DefaultTripCategoryID: tripCatID,
	})
}

// --- Categories ---

func (s *Service) ListCategories(ctx context.Context, direction string, includeInactive bool) ([]domain.Category, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	dir := strings.TrimSpace(strings.ToLower(direction))
	if dir != "" && dir != string(domain.DirectionExpense) && dir != string(domain.DirectionIncome) {
		return nil, fmt.Errorf("%w: invalid direction %q", domain.ErrBadRequest, direction)
	}
	return s.store.ListCategories(ctx, dir, includeInactive)
}

type CreateCategoryRequest struct {
	Direction string `json:"direction"`
	Name      string `json:"name"`
	Emoji     string `json:"emoji"`
	Color     string `json:"color"`
	SortOrder *int   `json:"sortOrder"`
	IsActive  *bool  `json:"isActive"`
}

func (s *Service) CreateCategory(ctx context.Context, req CreateCategoryRequest) (domain.Category, error) {
	if err := s.requireStore(); err != nil {
		return domain.Category{}, err
	}
	dir, err := parseDirection(req.Direction, false)
	if err != nil {
		return domain.Category{}, err
	}
	name := domain.CleanText(req.Name)
	if name == "" {
		return domain.Category{}, fmt.Errorf("%w: 分类名称不能为空", domain.ErrBadRequest)
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	color := domain.CleanText(req.Color)
	if color == "" {
		color = "#7E8594"
	}
	return s.store.CreateCategory(ctx, store.CreateCategoryInput{
		Direction: dir,
		Name:      name,
		Emoji:     domain.CleanText(req.Emoji),
		Color:     color,
		SortOrder: req.SortOrder,
		IsActive:  isActive,
	})
}

type UpdateCategoryRequest struct {
	Name      *string `json:"name"`
	Emoji     *string `json:"emoji"`
	Color     *string `json:"color"`
	SortOrder *int    `json:"sortOrder"`
	IsActive  *bool   `json:"isActive"`
}

func (s *Service) UpdateCategory(ctx context.Context, id int64, req UpdateCategoryRequest) (domain.Category, error) {
	if err := s.requireStore(); err != nil {
		return domain.Category{}, err
	}
	existing, err := s.store.GetCategoryByID(ctx, id)
	if err != nil {
		return domain.Category{}, err
	}
	name := existing.Name
	if req.Name != nil {
		name = domain.CleanText(*req.Name)
		if name == "" {
			return domain.Category{}, fmt.Errorf("%w: 分类名称不能为空", domain.ErrBadRequest)
		}
	}
	emoji := existing.Emoji
	if req.Emoji != nil {
		emoji = domain.CleanText(*req.Emoji)
	}
	color := existing.Color
	if req.Color != nil {
		color = domain.CleanText(*req.Color)
	}
	sortOrder := existing.SortOrder
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return s.store.UpdateCategory(ctx, id, store.UpdateCategoryInput{
		Name:      name,
		Emoji:     emoji,
		Color:     color,
		SortOrder: sortOrder,
		IsActive:  isActive,
	})
}

func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	return s.store.DeleteCategory(ctx, id)
}

type ReorderCategoriesRequest struct {
	Direction string  `json:"direction"`
	IDs       []int64 `json:"ids"`
}

func (s *Service) ReorderCategories(ctx context.Context, req ReorderCategoriesRequest) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	dir, err := parseDirection(req.Direction, false)
	if err != nil {
		return err
	}
	if len(req.IDs) == 0 {
		return fmt.Errorf("%w: ids 不能为空", domain.ErrBadRequest)
	}
	return s.store.ReorderCategories(ctx, dir, req.IDs)
}

// --- Accounts ---

func (s *Service) ListAccounts(ctx context.Context, includeInactive bool) ([]domain.Account, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	return s.store.ListAccounts(ctx, includeInactive)
}

type CreateAccountRequest struct {
	Name            string `json:"name"`
	DefaultCurrency string `json:"defaultCurrency"`
	SortOrder       *int   `json:"sortOrder"`
	IsActive        *bool  `json:"isActive"`
}

func (s *Service) CreateAccount(ctx context.Context, req CreateAccountRequest) (domain.Account, error) {
	if err := s.requireStore(); err != nil {
		return domain.Account{}, err
	}
	name := domain.CleanText(req.Name)
	if name == "" {
		return domain.Account{}, fmt.Errorf("%w: 账户名称不能为空", domain.ErrBadRequest)
	}
	cur := strings.ToUpper(domain.CleanText(req.DefaultCurrency))
	if cur == "" {
		cur = "CNY"
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return s.store.CreateAccount(ctx, store.CreateAccountInput{
		Name:            name,
		DefaultCurrency: cur,
		SortOrder:       req.SortOrder,
		IsActive:        isActive,
	})
}

type UpdateAccountRequest struct {
	Name            *string `json:"name"`
	DefaultCurrency *string `json:"defaultCurrency"`
	SortOrder       *int    `json:"sortOrder"`
	IsActive        *bool   `json:"isActive"`
}

func (s *Service) UpdateAccount(ctx context.Context, id int64, req UpdateAccountRequest) (domain.Account, error) {
	if err := s.requireStore(); err != nil {
		return domain.Account{}, err
	}
	existing, err := s.store.GetAccountByID(ctx, id)
	if err != nil {
		return domain.Account{}, err
	}
	name := existing.Name
	if req.Name != nil {
		name = domain.CleanText(*req.Name)
		if name == "" {
			return domain.Account{}, fmt.Errorf("%w: 账户名称不能为空", domain.ErrBadRequest)
		}
	}
	cur := existing.DefaultCurrency
	if req.DefaultCurrency != nil {
		cur = strings.ToUpper(domain.CleanText(*req.DefaultCurrency))
		if cur == "" {
			cur = "CNY"
		}
	}
	sortOrder := existing.SortOrder
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return s.store.UpdateAccount(ctx, id, store.UpdateAccountInput{
		Name:            name,
		DefaultCurrency: cur,
		SortOrder:       sortOrder,
		IsActive:        isActive,
	})
}

func (s *Service) DeleteAccount(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	return s.store.DeleteAccount(ctx, id)
}

type ReorderAccountsRequest struct {
	IDs []int64 `json:"ids"`
}

func (s *Service) ReorderAccounts(ctx context.Context, req ReorderAccountsRequest) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	if len(req.IDs) == 0 {
		return fmt.Errorf("%w: ids 不能为空", domain.ErrBadRequest)
	}
	return s.store.ReorderAccounts(ctx, req.IDs)
}

// --- API Tokens (Shortcuts write-only tokens) ---

func (s *Service) ListAPITokens(ctx context.Context) ([]domain.APIToken, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	return s.store.ListAPITokens(ctx)
}

type CreateAPITokenRequest struct {
	Name string `json:"name"`
}

func (s *Service) CreateAPIToken(ctx context.Context, req CreateAPITokenRequest) (domain.CreatedAPIToken, error) {
	if err := s.requireStore(); err != nil {
		return domain.CreatedAPIToken{}, err
	}
	name := domain.CleanText(req.Name)
	if name == "" {
		return domain.CreatedAPIToken{}, fmt.Errorf("%w: Token 名称不能为空", domain.ErrBadRequest)
	}

	rawBytes := make([]byte, 24)
	if _, err := rand.Read(rawBytes); err != nil {
		return domain.CreatedAPIToken{}, fmt.Errorf("generate token: %w", err)
	}
	plaintext := "kb_" + hex.EncodeToString(rawBytes)
	prefix := plaintext[:11]
	sum := sha256.Sum256([]byte(plaintext))
	hash := hex.EncodeToString(sum[:])

	item, err := s.store.CreateAPIToken(ctx, name, prefix, hash)
	if err != nil {
		return domain.CreatedAPIToken{}, err
	}
	return domain.CreatedAPIToken{
		Token: plaintext,
		Item:  item,
	}, nil
}

func (s *Service) RevokeAPIToken(ctx context.Context, id int64) (domain.APIToken, error) {
	if err := s.requireStore(); err != nil {
		return domain.APIToken{}, err
	}
	return s.store.RevokeAPIToken(ctx, id)
}

// --- Shared helpers ---

func parseDirection(raw string, defaultExpense bool) (domain.Direction, error) {
	switch strings.ToLower(domain.CleanText(raw)) {
	case "expense", "支出":
		return domain.DirectionExpense, nil
	case "income", "收入":
		return domain.DirectionIncome, nil
	case "":
		if defaultExpense {
			return domain.DirectionExpense, nil
		}
		return "", fmt.Errorf("%w: direction 必须为 expense 或 income", domain.ErrBadRequest)
	default:
		return "", fmt.Errorf("%w: 无效的收支类型 %q", domain.ErrBadRequest, raw)
	}
}

func validateOptionalForeign(amountRaw string, currencyRaw string, fallbackCurrency string) (*string, *string, error) {
	amtClean := domain.CleanText(amountRaw)
	curClean := strings.ToUpper(domain.CleanText(currencyRaw))
	if amtClean == "" {
		return nil, nil, nil
	}
	if curClean == "" {
		fb := strings.ToUpper(domain.CleanText(fallbackCurrency))
		if fb != "" && fb != "CNY" {
			curClean = fb
		}
	}
	if curClean == "" {
		return nil, nil, fmt.Errorf("%w: 填写外币金额时必须指定外币币种", domain.ErrBadRequest)
	}
	units, err := domain.ParseForeignUnits(amtClean)
	if err != nil || units <= 0 {
		return nil, nil, fmt.Errorf("%w: 外币金额必须为大于 0 的数字（最多 4 位小数）", domain.ErrBadRequest)
	}
	formatted := domain.FormatForeignUnits(units)
	return &formatted, &curClean, nil
}
