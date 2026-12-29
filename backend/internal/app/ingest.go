package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

type IngestTransactionRequest struct {
	OccurredAt      string                 `json:"occurredAt"`
	Direction       string                 `json:"direction"`
	Category        string                 `json:"category"`
	Amount          domain.FlexibleDecimal `json:"amount"`
	Account         string                 `json:"account"`
	Note            string                 `json:"note"`
	ForeignAmount   domain.FlexibleDecimal `json:"foreignAmount"`
	ForeignCurrency string                 `json:"foreignCurrency"`
	IdempotencyKey  string                 `json:"idempotencyKey"`
	IsTrip          domain.FlexibleBool    `json:"isTrip"`
}

type IngestTransactionResult struct {
	IsTrip      bool                `json:"isTrip"`
	Transaction *domain.Transaction `json:"transaction,omitempty"`
	Trip        *domain.TripSummary `json:"trip,omitempty"`
	Expense     *domain.TripExpense `json:"expense,omitempty"`
	Duplicate   bool                `json:"duplicate"`
	Summary     string              `json:"summary"`
}

// IngestTransaction handles unified fault-tolerant iOS Shortcuts recording.
// When req.IsTrip is false (default), records into the main ledger;
// when req.IsTrip is true, records into the sole active ongoing trip (failing if none is active).
func (s *Service) IngestTransaction(ctx context.Context, req IngestTransactionRequest) (IngestTransactionResult, error) {
	if err := s.requireStore(); err != nil {
		return IngestTransactionResult{}, err
	}

	if req.IsTrip.Bool() {
		return s.ingestActiveTripExpense(ctx, req)
	}

	// Fast path: check idempotency key before validating mutable lookup fields.
	var idempPtr *string
	if cleaned := domain.CleanText(req.IdempotencyKey); cleaned != "" {
		idempPtr = &cleaned
		if existing, found, err := s.store.GetTransactionByIdempotencyKey(ctx, cleaned); err != nil {
			return IngestTransactionResult{}, err
		} else if found {
			summary, _ := s.buildTransactionIngestSummary(ctx, existing)
			return IngestTransactionResult{
				IsTrip:      false,
				Transaction: &existing,
				Duplicate:   true,
				Summary:     summary,
			}, nil
		}
	}

	dir, err := parseDirection(req.Direction, true)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	occurredAt, err := domain.ParseOccurredAt(req.OccurredAt, s.Location(), s.Now())
	if err != nil {
		return IngestTransactionResult{}, err
	}
	cents, err := domain.ParseCNYCents(req.Amount.String())
	if err != nil || cents <= 0 {
		return IngestTransactionResult{}, fmt.Errorf("%w: 金额必须为大于 0 的数字（最多 2 位小数）", domain.ErrBadRequest)
	}

	cat, err := s.resolveCategoryByName(ctx, dir, req.Category)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	acc, err := s.resolveAccountByName(ctx, req.Account)
	if err != nil {
		return IngestTransactionResult{}, err
	}

	foreignAmt, foreignCur, err := validateOptionalForeign(req.ForeignAmount.String(), req.ForeignCurrency, acc.DefaultCurrency)
	if err != nil {
		return IngestTransactionResult{}, err
	}

	tx, duplicate, err := s.store.CreateTransaction(ctx, store.CreateTransactionInput{
		OccurredAt:      occurredAt,
		Direction:       dir,
		CategoryID:      cat.ID,
		AmountCNY:       domain.FormatCNYCents(cents),
		AccountID:       &acc.ID,
		Note:            domain.CleanText(req.Note),
		ForeignAmount:   foreignAmt,
		ForeignCurrency: foreignCur,
		IdempotencyKey:  idempPtr,
	})
	if err != nil {
		return IngestTransactionResult{}, err
	}

	summary, err := s.buildTransactionIngestSummary(ctx, tx)
	if err != nil {
		// Fall back to a summary without monthly rollup if aggregation fails.
		summary = formatTransactionShortLine(tx)
	}

	return IngestTransactionResult{
		IsTrip:      false,
		Transaction: &tx,
		Duplicate:   duplicate,
		Summary:     summary,
	}, nil
}

func (s *Service) ingestActiveTripExpense(ctx context.Context, req IngestTransactionRequest) (IngestTransactionResult, error) {
	var idempPtr *string
	if cleaned := domain.CleanText(req.IdempotencyKey); cleaned != "" {
		idempPtr = &cleaned
		if existing, found, err := s.store.GetTripExpenseByIdempotencyKey(ctx, cleaned); err != nil {
			return IngestTransactionResult{}, err
		} else if found {
			tripSummary, err := s.store.GetTripSummary(ctx, existing.TripID)
			if err != nil {
				return IngestTransactionResult{}, err
			}
			return IngestTransactionResult{
				IsTrip:    true,
				Trip:      &tripSummary,
				Expense:   &existing,
				Duplicate: true,
				Summary:   buildTripExpenseIngestSummary(tripSummary, existing),
			}, nil
		}
	}

	dir, err := parseDirection(req.Direction, true)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	if dir != domain.DirectionExpense {
		return IngestTransactionResult{}, fmt.Errorf("%w: 旅行记账仅支持支出，不支持收入", domain.ErrBadRequest)
	}

	activeTrip, ok, err := s.store.FindActiveOngoingTrip(ctx)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	if !ok {
		return IngestTransactionResult{}, fmt.Errorf("%w: 当前没有进行中的旅行，无法记入旅行账本，请先新建旅行", domain.ErrBadRequest)
	}

	occurredAt, err := domain.ParseOccurredAt(req.OccurredAt, s.Location(), s.Now())
	if err != nil {
		return IngestTransactionResult{}, err
	}
	cents, err := domain.ParseCNYCents(req.Amount.String())
	if err != nil || cents <= 0 {
		return IngestTransactionResult{}, fmt.Errorf("%w: 金额必须为大于 0 的数字（最多 2 位小数）", domain.ErrBadRequest)
	}
	cat, err := s.resolveCategoryByName(ctx, domain.DirectionExpense, req.Category)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	acc, err := s.resolveAccountByName(ctx, req.Account)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	foreignAmt, foreignCur, err := validateOptionalForeign(req.ForeignAmount.String(), req.ForeignCurrency, acc.DefaultCurrency)
	if err != nil {
		return IngestTransactionResult{}, err
	}

	expense, duplicate, err := s.store.CreateTripExpense(ctx, store.CreateTripExpenseInput{
		TripID:          activeTrip.ID,
		OccurredAt:      occurredAt,
		CategoryID:      cat.ID,
		AmountCNY:       domain.FormatCNYCents(cents),
		AccountID:       acc.ID,
		Note:            domain.CleanText(req.Note),
		ForeignAmount:   foreignAmt,
		ForeignCurrency: foreignCur,
		IdempotencyKey:  idempPtr,
	})
	if err != nil {
		return IngestTransactionResult{}, err
	}

	// Re-read trip summary to include updated totalCny in notification summary.
	updatedTrip, err := s.store.GetTripSummary(ctx, activeTrip.ID)
	if err != nil {
		return IngestTransactionResult{}, err
	}

	return IngestTransactionResult{
		IsTrip:    true,
		Trip:      &updatedTrip,
		Expense:   &expense,
		Duplicate: duplicate,
		Summary:   buildTripExpenseIngestSummary(updatedTrip, expense),
	}, nil
}

func (s *Service) resolveCategoryByName(ctx context.Context, dir domain.Direction, raw string) (domain.Category, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return domain.Category{}, fmt.Errorf("%w: 分类不能为空", domain.ErrBadRequest)
	}
	categories, err := s.store.ListCategories(ctx, string(dir), true)
	if err != nil {
		return domain.Category{}, err
	}

	// 1. Exact match on emoji+name or name (prefer active).
	if found, ok := matchCategoryExact(categories, cleaned, true); ok {
		return found, nil
	}
	if found, ok := matchCategoryExact(categories, cleaned, false); ok {
		return found, nil
	}

	// 2. Fuzzy match after stripping emojis, symbols, and whitespace.
	key := domain.NormalizeCategoryKey(cleaned)
	if key != "" {
		if found, ok := matchCategoryNormalized(categories, key, true); ok {
			return found, nil
		}
		if found, ok := matchCategoryNormalized(categories, key, false); ok {
			return found, nil
		}
	}

	return domain.Category{}, fmt.Errorf("%w: 未匹配到分类「%s」", domain.ErrBadRequest, cleaned)
}

func matchCategoryExact(list []domain.Category, target string, activeOnly bool) (domain.Category, bool) {
	for _, c := range list {
		if activeOnly && !c.IsActive {
			continue
		}
		if strings.EqualFold(c.Emoji+c.Name, target) || strings.EqualFold(c.Name, target) {
			return c, true
		}
	}
	return domain.Category{}, false
}

func matchCategoryNormalized(list []domain.Category, key string, activeOnly bool) (domain.Category, bool) {
	for _, c := range list {
		if activeOnly && !c.IsActive {
			continue
		}
		if domain.NormalizeCategoryKey(c.Name) == key || domain.NormalizeCategoryKey(c.Emoji+c.Name) == key {
			return c, true
		}
	}
	return domain.Category{}, false
}

func (s *Service) resolveAccountByName(ctx context.Context, raw string) (domain.Account, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return domain.Account{}, fmt.Errorf("%w: 账户不能为空", domain.ErrBadRequest)
	}
	accounts, err := s.store.ListAccounts(ctx, true)
	if err != nil {
		return domain.Account{}, err
	}
	for _, a := range accounts {
		if a.IsActive && strings.EqualFold(a.Name, cleaned) {
			return a, nil
		}
	}
	for _, a := range accounts {
		if strings.EqualFold(a.Name, cleaned) {
			return a, nil
		}
	}
	return domain.Account{}, fmt.Errorf("%w: 未匹配到账户「%s」", domain.ErrBadRequest, cleaned)
}

func (s *Service) buildTransactionIngestSummary(ctx context.Context, tx domain.Transaction) (string, error) {
	loc := s.Location()
	localTime := tx.OccurredAt.In(loc)
	monthStart := time.Date(localTime.Year(), localTime.Month(), 1, 0, 0, 0, 0, loc)
	monthEnd := monthStart.AddDate(0, 1, 0)

	monthTotalCents, err := s.store.MonthDirectionTotalCents(ctx, monthStart, monthEnd, tx.Direction)
	if err != nil {
		return "", err
	}
	label := "本月支出"
	if tx.Direction == domain.DirectionIncome {
		label = "本月收入"
	}
	return fmt.Sprintf("%s｜%s %s", formatTransactionShortLine(tx), label, domain.FormatCNYDisplay(monthTotalCents)), nil
}

func formatTransactionShortLine(tx domain.Transaction) string {
	cents, _ := domain.ParseCNYCents(tx.AmountCNY)
	catLabel := tx.CategoryEmoji + tx.CategoryName
	meta := tx.AccountName
	if tx.ForeignAmount != nil && tx.ForeignCurrency != nil {
		if meta != "" {
			meta = fmt.Sprintf("%s / %s %s", meta, *tx.ForeignAmount, *tx.ForeignCurrency)
		} else {
			meta = fmt.Sprintf("%s %s", *tx.ForeignAmount, *tx.ForeignCurrency)
		}
	}
	if meta != "" {
		return fmt.Sprintf("已记账：%s %s（%s）", catLabel, domain.FormatCNYDisplay(cents), meta)
	}
	return fmt.Sprintf("已记账：%s %s", catLabel, domain.FormatCNYDisplay(cents))
}

func buildTripExpenseIngestSummary(trip domain.TripSummary, exp domain.TripExpense) string {
	expCents, _ := domain.ParseCNYCents(exp.AmountCNY)
	tripTotalCents, _ := domain.ParseCNYCents(trip.TotalCNY)
	catLabel := exp.CategoryEmoji + exp.CategoryName
	meta := exp.AccountName
	if exp.ForeignAmount != nil && exp.ForeignCurrency != nil {
		meta = fmt.Sprintf("%s / %s %s", meta, *exp.ForeignAmount, *exp.ForeignCurrency)
	}
	return fmt.Sprintf(
		"已记入旅行「%s」：%s %s（%s）｜本次旅行累计 %s",
		trip.Name,
		catLabel,
		domain.FormatCNYDisplay(expCents),
		meta,
		domain.FormatCNYDisplay(tripTotalCents),
	)
}
