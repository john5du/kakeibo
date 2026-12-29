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
}

type IngestTransactionResult struct {
	Transaction domain.Transaction `json:"transaction"`
	Duplicate   bool               `json:"duplicate"`
	Summary     string             `json:"summary"`
}

type IngestTripExpenseRequest struct {
	TripName        string                 `json:"tripName"`
	OccurredAt      string                 `json:"occurredAt"`
	Category        string                 `json:"category"`
	Amount          domain.FlexibleDecimal `json:"amount"`
	Account         string                 `json:"account"`
	Note            string                 `json:"note"`
	ForeignAmount   domain.FlexibleDecimal `json:"foreignAmount"`
	ForeignCurrency string                 `json:"foreignCurrency"`
	IdempotencyKey  string                 `json:"idempotencyKey"`
}

type IngestTripExpenseResult struct {
	Trip      domain.TripSummary `json:"trip"`
	Expense   domain.TripExpense `json:"expense"`
	Duplicate bool               `json:"duplicate"`
	Summary   string             `json:"summary"`
}

// IngestTransaction handles fault-tolerant iOS Shortcuts main-ledger recording.
func (s *Service) IngestTransaction(ctx context.Context, req IngestTransactionRequest) (IngestTransactionResult, error) {
	if err := s.requireStore(); err != nil {
		return IngestTransactionResult{}, err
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
				Transaction: existing,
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
		Transaction: tx,
		Duplicate:   duplicate,
		Summary:     summary,
	}, nil
}

// IngestTripExpense handles fault-tolerant iOS Shortcuts trip expense recording.
func (s *Service) IngestTripExpense(ctx context.Context, req IngestTripExpenseRequest) (IngestTripExpenseResult, error) {
	if err := s.requireStore(); err != nil {
		return IngestTripExpenseResult{}, err
	}

	var idempPtr *string
	if cleaned := domain.CleanText(req.IdempotencyKey); cleaned != "" {
		idempPtr = &cleaned
		if existing, found, err := s.store.GetTripExpenseByIdempotencyKey(ctx, cleaned); err != nil {
			return IngestTripExpenseResult{}, err
		} else if found {
			tripSummary, err := s.store.GetTripSummary(ctx, existing.TripID)
			if err != nil {
				return IngestTripExpenseResult{}, err
			}
			return IngestTripExpenseResult{
				Trip:      tripSummary,
				Expense:   existing,
				Duplicate: true,
				Summary:   buildTripExpenseIngestSummary(tripSummary, existing),
			}, nil
		}
	}

	// Resolve target trip: explicit tripName or latest active ongoing trip.
	var tripSummary domain.TripSummary
	if tripName := domain.CleanText(req.TripName); tripName != "" {
		foundTrip, ok, err := s.store.FindTripByName(ctx, tripName)
		if err != nil {
			return IngestTripExpenseResult{}, err
		}
		if !ok {
			return IngestTripExpenseResult{}, fmt.Errorf("%w: 未找到名为「%s」的旅行", domain.ErrBadRequest, tripName)
		}
		tripSummary = foundTrip
	} else {
		ongoing, ok, err := s.store.FindActiveOngoingTrip(ctx)
		if err != nil {
			return IngestTripExpenseResult{}, err
		}
		if !ok {
			return IngestTripExpenseResult{}, fmt.Errorf("%w: 当前没有进行中的旅行，请先新建旅行或在请求中指定 tripName", domain.ErrBadRequest)
		}
		tripSummary = ongoing
	}

	occurredAt, err := domain.ParseOccurredAt(req.OccurredAt, s.Location(), s.Now())
	if err != nil {
		return IngestTripExpenseResult{}, err
	}
	cents, err := domain.ParseCNYCents(req.Amount.String())
	if err != nil || cents <= 0 {
		return IngestTripExpenseResult{}, fmt.Errorf("%w: 金额必须为大于 0 的数字（最多 2 位小数）", domain.ErrBadRequest)
	}
	cat, err := s.resolveCategoryByName(ctx, domain.DirectionExpense, req.Category)
	if err != nil {
		return IngestTripExpenseResult{}, err
	}
	acc, err := s.resolveAccountByName(ctx, req.Account)
	if err != nil {
		return IngestTripExpenseResult{}, err
	}
	foreignAmt, foreignCur, err := validateOptionalForeign(req.ForeignAmount.String(), req.ForeignCurrency, acc.DefaultCurrency)
	if err != nil {
		return IngestTripExpenseResult{}, err
	}

	expense, duplicate, err := s.store.CreateTripExpense(ctx, store.CreateTripExpenseInput{
		TripID:          tripSummary.ID,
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
		return IngestTripExpenseResult{}, err
	}

	// Re-read trip summary to include updated totalCny in notification summary.
	updatedTrip, err := s.store.GetTripSummary(ctx, tripSummary.ID)
	if err != nil {
		return IngestTripExpenseResult{}, err
	}

	return IngestTripExpenseResult{
		Trip:      updatedTrip,
		Expense:   expense,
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
