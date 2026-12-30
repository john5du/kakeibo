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
	cfg           config.Config
	store         *store.Store
	nowFn         func() time.Time
	recurringWake chan struct{}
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
		cfg:           cfg,
		store:         st,
		nowFn:         time.Now,
		recurringWake: make(chan struct{}, 1),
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
	tz := config.DefaultTimezone
	if s != nil && strings.TrimSpace(s.cfg.Timezone) != "" {
		tz = s.cfg.Timezone
	}
	return domain.VersionInfo{
		Version:      version.Value,
		Timezone:     tz,
		DatabaseType: "postgres",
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
func (s *Service) VerifyAPIToken(ctx context.Context, rawToken string) (domain.VerifiedAPIToken, error) {
	if s == nil || s.store == nil {
		return domain.VerifiedAPIToken{}, nil
	}
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return domain.VerifiedAPIToken{}, nil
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
	return s.store.GetSettings(ctx, s.Location())
}

type UpdateSettingsRequest struct {
	BookName              string `json:"bookName"`
	BaseCurrency          string `json:"baseCurrency"`
	DefaultTripCategoryID *int64 `json:"defaultTripCategoryId"`
}

func (s *Service) UpdateSettings(ctx context.Context, req UpdateSettingsRequest) (domain.LedgerSettings, error) {
	if err := s.requireStore(); err != nil {
		return domain.LedgerSettings{}, err
	}
	loc := s.Location()
	current, err := s.store.GetSettings(ctx, loc)
	if err != nil {
		return domain.LedgerSettings{}, err
	}

	bookName := domain.CleanText(req.BookName)
	if bookName == "" {
		bookName = current.BookName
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

	updated, err := s.store.UpdateSettings(ctx, store.UpdateSettingsInput{
		BookName:              bookName,
		BaseCurrency:          baseCurrency,
		DefaultTripCategoryID: tripCatID,
	}, loc)
	if err != nil {
		return domain.LedgerSettings{}, err
	}
	s.recordOperationLog(
		ctx,
		"settings.update",
		"settings",
		int64Ptr(1),
		fmt.Sprintf("更新账本配置「%s」", updated.BookName),
		map[string]any{
			"before": map[string]any{
				"bookName":              current.BookName,
				"baseCurrency":          current.BaseCurrency,
				"defaultTripCategoryId": current.DefaultTripCategoryID,
			},
			"after": map[string]any{
				"bookName":              updated.BookName,
				"baseCurrency":          updated.BaseCurrency,
				"defaultTripCategoryId": updated.DefaultTripCategoryID,
			},
		},
	)
	return updated, nil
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
	created, err := s.store.CreateCategory(ctx, store.CreateCategoryInput{
		Direction: dir,
		Name:      name,
		Emoji:     domain.CleanText(req.Emoji),
		Color:     color,
		SortOrder: req.SortOrder,
		IsActive:  isActive,
	})
	if err != nil {
		return domain.Category{}, err
	}
	s.recordOperationLog(
		ctx,
		"category.create",
		"category",
		&created.ID,
		fmt.Sprintf("新增%s分类「%s」", directionLabelCN(created.Direction), strings.TrimSpace(created.Emoji+created.Name)),
		map[string]any{
			"direction": string(created.Direction),
			"name":      created.Name,
			"emoji":     created.Emoji,
			"color":     created.Color,
			"isActive":  created.IsActive,
		},
	)
	return created, nil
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
	updated, err := s.store.UpdateCategory(ctx, id, store.UpdateCategoryInput{
		Name:      name,
		Emoji:     emoji,
		Color:     color,
		SortOrder: sortOrder,
		IsActive:  isActive,
	})
	if err != nil {
		return domain.Category{}, err
	}
	statusNote := activationNote(existing.IsActive, updated.IsActive, updated.PausedRecurringRules)
	s.recordOperationLog(
		ctx,
		"category.update",
		"category",
		&updated.ID,
		fmt.Sprintf("更新%s分类「%s」%s", directionLabelCN(updated.Direction), strings.TrimSpace(updated.Emoji+updated.Name), statusNote),
		map[string]any{
			"direction": string(updated.Direction),
			"before": map[string]any{
				"name":     existing.Name,
				"emoji":    existing.Emoji,
				"color":    existing.Color,
				"isActive": existing.IsActive,
			},
			"after": map[string]any{
				"name":     updated.Name,
				"emoji":    updated.Emoji,
				"color":    updated.Color,
				"isActive": updated.IsActive,
			},
		},
	)
	return updated, nil
}

func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	existing, err := s.store.GetCategoryByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteCategory(ctx, id); err != nil {
		return err
	}
	s.recordOperationLog(
		ctx,
		"category.delete",
		"category",
		&id,
		fmt.Sprintf("删除%s分类「%s」", directionLabelCN(existing.Direction), strings.TrimSpace(existing.Emoji+existing.Name)),
		map[string]any{
			"direction": string(existing.Direction),
			"name":      existing.Name,
			"emoji":     existing.Emoji,
		},
	)
	return nil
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
	if err := s.store.ReorderCategories(ctx, dir, req.IDs); err != nil {
		return err
	}
	s.recordOperationLog(
		ctx,
		"category.reorder",
		"category",
		nil,
		fmt.Sprintf("调整%s分类排序（共 %d 项）", directionLabelCN(dir), len(req.IDs)),
		map[string]any{
			"direction": string(dir),
			"ids":       req.IDs,
		},
	)
	return nil
}

// --- Accounts ---

func (s *Service) ListAccounts(ctx context.Context, includeInactive bool) ([]domain.Account, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	return s.store.ListAccounts(ctx, includeInactive)
}

type CreateAccountRequest struct {
	Name            string                  `json:"name"`
	DefaultCurrency string                  `json:"defaultCurrency"`
	FeeEnabled      *bool                   `json:"feeEnabled"`
	FeeRate         *domain.FlexibleDecimal `json:"feeRate"`
	FeeThresholdCNY *domain.FlexibleDecimal `json:"feeThresholdCny"`
	SortOrder       *int                    `json:"sortOrder"`
	IsActive        *bool                   `json:"isActive"`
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
	feeEnabled := req.FeeEnabled != nil && *req.FeeEnabled
	rateRaw := ""
	if req.FeeRate != nil {
		rateRaw = req.FeeRate.String()
	}
	thresholdRaw := ""
	if req.FeeThresholdCNY != nil {
		thresholdRaw = req.FeeThresholdCNY.String()
	}
	feeRate, feeThreshold, err := validateAccountFeeConfig(feeEnabled, rateRaw, thresholdRaw)
	if err != nil {
		return domain.Account{}, err
	}

	created, err := s.store.CreateAccount(ctx, store.CreateAccountInput{
		Name:            name,
		DefaultCurrency: cur,
		FeeEnabled:      feeEnabled,
		FeeRate:         feeRate,
		FeeThresholdCNY: feeThreshold,
		SortOrder:       req.SortOrder,
		IsActive:        isActive,
	})
	if err != nil {
		return domain.Account{}, err
	}
	s.recordOperationLog(
		ctx,
		"account.create",
		"account",
		&created.ID,
		fmt.Sprintf("新增账户「%s」（%s%s）", created.Name, created.DefaultCurrency, formatAccountFeeNote(created)),
		map[string]any{
			"name":            created.Name,
			"defaultCurrency": created.DefaultCurrency,
			"feeEnabled":      created.FeeEnabled,
			"feeRate":         created.FeeRate,
			"feeThresholdCny": created.FeeThresholdCNY,
			"isActive":        created.IsActive,
		},
	)
	return created, nil
}

type UpdateAccountRequest struct {
	Name            *string                 `json:"name"`
	DefaultCurrency *string                 `json:"defaultCurrency"`
	FeeEnabled      *bool                   `json:"feeEnabled"`
	FeeRate         *domain.FlexibleDecimal `json:"feeRate"`
	FeeThresholdCNY *domain.FlexibleDecimal `json:"feeThresholdCny"`
	SortOrder       *int                    `json:"sortOrder"`
	IsActive        *bool                   `json:"isActive"`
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
	feeEnabled := existing.FeeEnabled
	if req.FeeEnabled != nil {
		feeEnabled = *req.FeeEnabled
	}
	rateRaw := existing.FeeRate
	if req.FeeRate != nil {
		rateRaw = req.FeeRate.String()
	}
	thresholdRaw := existing.FeeThresholdCNY
	if req.FeeThresholdCNY != nil {
		thresholdRaw = req.FeeThresholdCNY.String()
	}
	feeRate, feeThreshold, err := validateAccountFeeConfig(feeEnabled, rateRaw, thresholdRaw)
	if err != nil {
		return domain.Account{}, err
	}
	sortOrder := existing.SortOrder
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	updated, err := s.store.UpdateAccount(ctx, id, store.UpdateAccountInput{
		Name:            name,
		DefaultCurrency: cur,
		FeeEnabled:      feeEnabled,
		FeeRate:         feeRate,
		FeeThresholdCNY: feeThreshold,
		SortOrder:       sortOrder,
		IsActive:        isActive,
	})
	if err != nil {
		return domain.Account{}, err
	}
	statusNote := activationNote(existing.IsActive, updated.IsActive, updated.PausedRecurringRules)
	s.recordOperationLog(
		ctx,
		"account.update",
		"account",
		&updated.ID,
		fmt.Sprintf("更新账户「%s」（%s%s）%s", updated.Name, updated.DefaultCurrency, formatAccountFeeNote(updated), statusNote),
		map[string]any{
			"before": map[string]any{
				"name":            existing.Name,
				"defaultCurrency": existing.DefaultCurrency,
				"feeEnabled":      existing.FeeEnabled,
				"feeRate":         existing.FeeRate,
				"feeThresholdCny": existing.FeeThresholdCNY,
				"isActive":        existing.IsActive,
			},
			"after": map[string]any{
				"name":            updated.Name,
				"defaultCurrency": updated.DefaultCurrency,
				"feeEnabled":      updated.FeeEnabled,
				"feeRate":         updated.FeeRate,
				"feeThresholdCny": updated.FeeThresholdCNY,
				"isActive":        updated.IsActive,
			},
		},
	)
	return updated, nil
}

func (s *Service) DeleteAccount(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	existing, err := s.store.GetAccountByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteAccount(ctx, id); err != nil {
		return err
	}
	s.recordOperationLog(
		ctx,
		"account.delete",
		"account",
		&id,
		fmt.Sprintf("删除账户「%s」（%s）", existing.Name, existing.DefaultCurrency),
		map[string]any{
			"name":            existing.Name,
			"defaultCurrency": existing.DefaultCurrency,
		},
	)
	return nil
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
	if err := s.store.ReorderAccounts(ctx, req.IDs); err != nil {
		return err
	}
	s.recordOperationLog(
		ctx,
		"account.reorder",
		"account",
		nil,
		fmt.Sprintf("调整账户排序（共 %d 项）", len(req.IDs)),
		map[string]any{"ids": req.IDs},
	)
	return nil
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
	s.recordOperationLog(
		ctx,
		"token.create",
		"api_token",
		&item.ID,
		fmt.Sprintf("生成快捷指令 Key「%s」(%s…)", item.Name, item.TokenPrefix),
		map[string]any{
			"name":        item.Name,
			"tokenPrefix": item.TokenPrefix,
		},
	)
	return domain.CreatedAPIToken{
		Token: plaintext,
		Item:  item,
	}, nil
}

func (s *Service) RevokeAPIToken(ctx context.Context, id int64) (domain.APIToken, error) {
	if err := s.requireStore(); err != nil {
		return domain.APIToken{}, err
	}
	revoked, err := s.store.RevokeAPIToken(ctx, id)
	if err != nil {
		return domain.APIToken{}, err
	}
	s.recordOperationLog(
		ctx,
		"token.revoke",
		"api_token",
		&revoked.ID,
		fmt.Sprintf("吊销快捷指令 Key「%s」(%s…)", revoked.Name, revoked.TokenPrefix),
		map[string]any{
			"name":        revoked.Name,
			"tokenPrefix": revoked.TokenPrefix,
		},
	)
	return revoked, nil
}

func (s *Service) DeleteAPIToken(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	deleted, err := s.store.DeleteAPIToken(ctx, id)
	if err != nil {
		return err
	}
	s.recordOperationLog(
		ctx,
		"token.delete",
		"api_token",
		&deleted.ID,
		fmt.Sprintf("删除快捷指令 Key「%s」(%s…)", deleted.Name, deleted.TokenPrefix),
		map[string]any{
			"name":        deleted.Name,
			"tokenPrefix": deleted.TokenPrefix,
			"wasActive":   deleted.IsActive,
		},
	)
	return nil
}

// --- Shared helpers ---

func activationNote(wasActive, isActive bool, pausedRules int64) string {
	note := ""
	if wasActive != isActive {
		if isActive {
			note = "（已启用）"
		} else {
			note = "（已停用）"
		}
	}
	if pausedRules > 0 {
		note += fmt.Sprintf("，已暂停 %d 条自动记账规则", pausedRules)
	}
	return note
}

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

func validateAccountFeeConfig(enabled bool, rateRaw string, thresholdRaw string) (string, string, error) {
	rateScaled, err := domain.ParseFeeRateScaled(rateRaw)
	if err != nil {
		return "", "", err
	}
	if enabled && rateScaled <= 0 {
		return "", "", fmt.Errorf("%w: 启用手续费时，手续费比例必须大于 0", domain.ErrBadRequest)
	}
	var thresholdCents int64
	if cleaned := domain.CleanText(thresholdRaw); cleaned != "" {
		thresholdCents, err = domain.ParseCNYCents(cleaned)
		if err != nil || thresholdCents < 0 {
			return "", "", fmt.Errorf("%w: 手续费起收阈值必须为非负数字（最多 2 位小数）", domain.ErrBadRequest)
		}
	}
	return domain.FormatFeeRateScaled(rateScaled), domain.FormatCNYCents(thresholdCents), nil
}

func validateOptionalFee(raw string, dir domain.Direction, amountCents int64) (string, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return "0.00", nil
	}
	feeCents, err := domain.ParseCNYCents(cleaned)
	if err != nil || feeCents < 0 {
		return "", fmt.Errorf("%w: 手续费必须为非负数字（最多 2 位小数）", domain.ErrBadRequest)
	}
	if feeCents > 0 {
		if dir != domain.DirectionExpense {
			return "", fmt.Errorf("%w: 收入不支持设置手续费", domain.ErrBadRequest)
		}
		if feeCents >= amountCents {
			return "", fmt.Errorf("%w: 手续费必须小于总金额", domain.ErrBadRequest)
		}
	}
	return domain.FormatCNYCents(feeCents), nil
}

func formatAccountFeeNote(acc domain.Account) string {
	if !acc.FeeEnabled {
		return ""
	}
	rateLabel := domain.FormatFeeRatePercent(acc.FeeRate)
	thresholdCents, err := domain.ParseCNYCents(acc.FeeThresholdCNY)
	if err == nil && thresholdCents > 0 {
		return fmt.Sprintf("，>%s 收 %s 手续费", domain.FormatCNYDisplay(thresholdCents), rateLabel)
	}
	return fmt.Sprintf("，%s 手续费", rateLabel)
}
