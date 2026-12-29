package app

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

// --- Transactions ---

func (s *Service) ListTransactions(ctx context.Context, filter domain.TransactionFilter) (domain.TransactionListResult, error) {
	if err := s.requireStore(); err != nil {
		return domain.TransactionListResult{}, err
	}
	if filter.Direction != "" {
		dir, err := parseDirection(filter.Direction, false)
		if err != nil {
			return domain.TransactionListResult{}, err
		}
		filter.Direction = string(dir)
	}
	if filter.Month != 0 && (filter.Month < 1 || filter.Month > 12) {
		return domain.TransactionListResult{}, fmt.Errorf("%w: month 必须在 1 到 12 之间", domain.ErrBadRequest)
	}
	if filter.Month != 0 && filter.Year == 0 {
		filter.Year = s.Now().Year()
	}
	return s.store.ListTransactions(ctx, filter, s.Location())
}

func (s *Service) GetTransaction(ctx context.Context, id int64) (domain.Transaction, error) {
	if err := s.requireStore(); err != nil {
		return domain.Transaction{}, err
	}
	return s.store.GetTransactionByID(ctx, id)
}

type CreateTransactionRequest struct {
	OccurredAt      string                 `json:"occurredAt"`
	Direction       string                 `json:"direction"`
	CategoryID      int64                  `json:"categoryId"`
	AmountCNY       domain.FlexibleDecimal `json:"amountCny"`
	AccountID       *int64                 `json:"accountId"`
	Note            string                 `json:"note"`
	ForeignAmount   domain.FlexibleDecimal `json:"foreignAmount"`
	ForeignCurrency string                 `json:"foreignCurrency"`
	IdempotencyKey  string                 `json:"idempotencyKey"`
	IsTrip          domain.FlexibleBool    `json:"isTrip"`
}

type CreateTripExpenseRecordResult struct {
	IsTrip  bool               `json:"isTrip"`
	Trip    domain.TripSummary `json:"trip"`
	Expense domain.TripExpense `json:"expense"`
}

func (s *Service) CreateTransaction(ctx context.Context, req CreateTransactionRequest) (domain.Transaction, bool, error) {
	if err := s.requireStore(); err != nil {
		return domain.Transaction{}, false, err
	}
	dir, err := parseDirection(req.Direction, false)
	if err != nil {
		return domain.Transaction{}, false, err
	}
	occurredAt, err := domain.ParseOccurredAt(req.OccurredAt, s.Location(), s.Now())
	if err != nil {
		return domain.Transaction{}, false, err
	}
	cents, err := domain.ParseCNYCents(req.AmountCNY.String())
	if err != nil || cents <= 0 {
		return domain.Transaction{}, false, fmt.Errorf("%w: 金额必须为大于 0 的正数（最多 2 位小数）", domain.ErrBadRequest)
	}
	if req.CategoryID <= 0 {
		return domain.Transaction{}, false, fmt.Errorf("%w: 请选择分类", domain.ErrBadRequest)
	}
	cat, err := s.store.GetCategoryByID(ctx, req.CategoryID)
	if err != nil {
		return domain.Transaction{}, false, fmt.Errorf("%w: 分类不存在", domain.ErrBadRequest)
	}
	if cat.Direction != dir {
		return domain.Transaction{}, false, fmt.Errorf("%w: 所选分类与收支类型不匹配", domain.ErrBadRequest)
	}

	if req.AccountID == nil || *req.AccountID <= 0 {
		return domain.Transaction{}, false, fmt.Errorf("%w: 请选择账户", domain.ErrBadRequest)
	}
	acc, err := s.store.GetAccountByID(ctx, *req.AccountID)
	if err != nil {
		return domain.Transaction{}, false, fmt.Errorf("%w: 账户不存在", domain.ErrBadRequest)
	}

	foreignAmt, foreignCur, err := validateOptionalForeign(req.ForeignAmount.String(), req.ForeignCurrency, acc.DefaultCurrency)
	if err != nil {
		return domain.Transaction{}, false, err
	}

	var idempPtr *string
	if cleaned := domain.CleanText(req.IdempotencyKey); cleaned != "" {
		idempPtr = &cleaned
	}

	created, duplicate, err := s.store.CreateTransaction(ctx, store.CreateTransactionInput{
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
		return domain.Transaction{}, false, err
	}
	if !duplicate {
		s.recordOperationLog(
			ctx,
			"transaction.create",
			"transaction",
			&created.ID,
			formatTxAuditSummary("新增", created),
			txAuditSnapshot(created, s.Location()),
		)
	}
	return created, duplicate, nil
}

// CreateActiveTripExpense records a travel expense into the sole active ongoing trip.
// Fails with ErrBadRequest if no trip is currently active.
func (s *Service) CreateActiveTripExpense(ctx context.Context, req CreateTransactionRequest) (CreateTripExpenseRecordResult, bool, error) {
	if err := s.requireStore(); err != nil {
		return CreateTripExpenseRecordResult{}, false, err
	}

	// Fast path: idempotent retry returns existing trip expense even if trip was settled later.
	if cleaned := domain.CleanText(req.IdempotencyKey); cleaned != "" {
		if existing, found, err := s.store.GetTripExpenseByIdempotencyKey(ctx, cleaned); err != nil {
			return CreateTripExpenseRecordResult{}, false, err
		} else if found {
			tripSummary, err := s.store.GetTripSummary(ctx, existing.TripID)
			if err != nil {
				return CreateTripExpenseRecordResult{}, false, err
			}
			return CreateTripExpenseRecordResult{
				IsTrip:  true,
				Trip:    tripSummary,
				Expense: existing,
			}, true, nil
		}
	}

	dir, err := parseDirection(req.Direction, true)
	if err != nil {
		return CreateTripExpenseRecordResult{}, false, err
	}
	if dir != domain.DirectionExpense {
		return CreateTripExpenseRecordResult{}, false, fmt.Errorf("%w: 旅行记账仅支持支出，不支持收入", domain.ErrBadRequest)
	}

	activeTrip, found, err := s.store.FindActiveOngoingTrip(ctx)
	if err != nil {
		return CreateTripExpenseRecordResult{}, false, err
	}
	if !found {
		return CreateTripExpenseRecordResult{}, false, fmt.Errorf("%w: 当前没有进行中的旅行，无法记入旅行账本，请先新建旅行", domain.ErrBadRequest)
	}

	if req.AccountID == nil || *req.AccountID <= 0 {
		return CreateTripExpenseRecordResult{}, false, fmt.Errorf("%w: 请选择账户", domain.ErrBadRequest)
	}
	if req.CategoryID <= 0 {
		return CreateTripExpenseRecordResult{}, false, fmt.Errorf("%w: 请选择支出分类", domain.ErrBadRequest)
	}

	expense, duplicate, err := s.CreateTripExpense(ctx, activeTrip.ID, CreateTripExpenseRequest{
		OccurredAt:      req.OccurredAt,
		CategoryID:      req.CategoryID,
		AmountCNY:       req.AmountCNY,
		AccountID:       *req.AccountID,
		Note:            req.Note,
		ForeignAmount:   req.ForeignAmount,
		ForeignCurrency: req.ForeignCurrency,
		IdempotencyKey:  req.IdempotencyKey,
	})
	if err != nil {
		return CreateTripExpenseRecordResult{}, false, err
	}

	updatedTrip, err := s.store.GetTripSummary(ctx, expense.TripID)
	if err != nil {
		return CreateTripExpenseRecordResult{}, false, err
	}

	return CreateTripExpenseRecordResult{
		IsTrip:  true,
		Trip:    updatedTrip,
		Expense: expense,
	}, duplicate, nil
}

type UpdateTransactionRequest struct {
	OccurredAt      string                 `json:"occurredAt"`
	Direction       string                 `json:"direction"`
	CategoryID      int64                  `json:"categoryId"`
	AmountCNY       domain.FlexibleDecimal `json:"amountCny"`
	AccountID       *int64                 `json:"accountId"`
	Note            string                 `json:"note"`
	ForeignAmount   domain.FlexibleDecimal `json:"foreignAmount"`
	ForeignCurrency string                 `json:"foreignCurrency"`
}

func (s *Service) UpdateTransaction(ctx context.Context, id int64, req UpdateTransactionRequest) (domain.Transaction, error) {
	if err := s.requireStore(); err != nil {
		return domain.Transaction{}, err
	}
	dir, err := parseDirection(req.Direction, false)
	if err != nil {
		return domain.Transaction{}, err
	}
	occurredAt, err := domain.ParseOccurredAt(req.OccurredAt, s.Location(), s.Now())
	if err != nil {
		return domain.Transaction{}, err
	}
	cents, err := domain.ParseCNYCents(req.AmountCNY.String())
	if err != nil || cents <= 0 {
		return domain.Transaction{}, fmt.Errorf("%w: 金额必须为大于 0 的正数（最多 2 位小数）", domain.ErrBadRequest)
	}
	cat, err := s.store.GetCategoryByID(ctx, req.CategoryID)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("%w: 分类不存在", domain.ErrBadRequest)
	}
	if cat.Direction != dir {
		return domain.Transaction{}, fmt.Errorf("%w: 所选分类与收支类型不匹配", domain.ErrBadRequest)
	}
	if req.AccountID == nil || *req.AccountID <= 0 {
		return domain.Transaction{}, fmt.Errorf("%w: 请选择账户", domain.ErrBadRequest)
	}
	acc, err := s.store.GetAccountByID(ctx, *req.AccountID)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("%w: 账户不存在", domain.ErrBadRequest)
	}
	foreignAmt, foreignCur, err := validateOptionalForeign(req.ForeignAmount.String(), req.ForeignCurrency, acc.DefaultCurrency)
	if err != nil {
		return domain.Transaction{}, err
	}

	before, err := s.store.GetTransactionByID(ctx, id)
	if err != nil {
		return domain.Transaction{}, err
	}
	updated, err := s.store.UpdateTransaction(ctx, id, store.UpdateTransactionInput{
		OccurredAt:      occurredAt,
		Direction:       dir,
		CategoryID:      cat.ID,
		AmountCNY:       domain.FormatCNYCents(cents),
		AccountID:       &acc.ID,
		Note:            domain.CleanText(req.Note),
		ForeignAmount:   foreignAmt,
		ForeignCurrency: foreignCur,
	})
	if err != nil {
		return domain.Transaction{}, err
	}
	loc := s.Location()
	s.recordOperationLog(
		ctx,
		"transaction.update",
		"transaction",
		&updated.ID,
		formatTxAuditSummary("编辑", updated),
		map[string]any{
			"before": txAuditSnapshot(before, loc),
			"after":  txAuditSnapshot(updated, loc),
		},
	)
	return updated, nil
}

func (s *Service) DeleteTransaction(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	before, err := s.store.GetTransactionByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteTransaction(ctx, id); err != nil {
		return err
	}
	s.recordOperationLog(
		ctx,
		"transaction.delete",
		"transaction",
		&id,
		formatTxAuditSummary("删除", before),
		txAuditSnapshot(before, s.Location()),
	)
	return nil
}

func (s *Service) NoteSuggestions(ctx context.Context, query string, direction string, categoryID int64, limit int) ([]domain.NoteSuggestion, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if direction != "" {
		dir, err := parseDirection(direction, false)
		if err != nil {
			return nil, err
		}
		direction = string(dir)
	}
	return s.store.NoteSuggestions(ctx, query, direction, categoryID, limit)
}

// --- Analytics ---

func (s *Service) GetYearlyAnalytics(ctx context.Context, year int) (domain.YearlyAnalytics, error) {
	if err := s.requireStore(); err != nil {
		return domain.YearlyAnalytics{}, err
	}
	now := s.Now()
	if year <= 0 {
		year = now.Year()
	}
	if year < 1970 || year > 2100 {
		return domain.YearlyAnalytics{}, fmt.Errorf("%w: 无效的年份 %d", domain.ErrBadRequest, year)
	}
	return s.store.GetYearlyAnalytics(ctx, year, s.Location(), now)
}

func (s *Service) GetMonthlyAnalytics(ctx context.Context, year int, month int) (domain.MonthlyAnalytics, error) {
	if err := s.requireStore(); err != nil {
		return domain.MonthlyAnalytics{}, err
	}
	now := s.Now()
	if year <= 0 {
		year = now.Year()
	}
	if month <= 0 {
		month = int(now.Month())
	}
	if year < 1970 || year > 2100 || month < 1 || month > 12 {
		return domain.MonthlyAnalytics{}, fmt.Errorf("%w: 无效的年月 %d-%02d", domain.ErrBadRequest, year, month)
	}
	return s.store.GetMonthlyAnalytics(ctx, year, month, s.Location())
}

// --- Import & Export ---

func (s *Service) ImportBundle(ctx context.Context, req domain.ImportBundleRequest) (domain.ImportBundleResult, error) {
	if err := s.requireStore(); err != nil {
		return domain.ImportBundleResult{}, err
	}
	res, err := s.store.ImportBundle(ctx, req, s.Location(), s.Now())
	if err != nil {
		return domain.ImportBundleResult{}, err
	}
	importCtx := ensureActorSource(ctx, domain.OperationSourceImport)
	s.recordOperationLog(
		importCtx,
		"import.bundle",
		"import",
		nil,
		fmt.Sprintf(
			"批量导入：主账 +%d（跳过 %d）、旅行 +%d、旅行明细 +%d（跳过 %d）、结账 +%d",
			res.TransactionsInserted,
			res.TransactionsSkipped,
			res.TripsCreated,
			res.TripExpensesInserted,
			res.TripExpensesSkipped,
			res.TripsSettled,
		),
		map[string]any{
			"categoriesCreated":    res.CategoriesCreated,
			"accountsCreated":      res.AccountsCreated,
			"transactionsInserted": res.TransactionsInserted,
			"transactionsSkipped":  res.TransactionsSkipped,
			"tripsCreated":         res.TripsCreated,
			"tripExpensesInserted": res.TripExpensesInserted,
			"tripExpensesSkipped":  res.TripExpensesSkipped,
			"tripsSettled":         res.TripsSettled,
		},
	)
	return res, nil
}

func (s *Service) ExportTransactionsCSV(ctx context.Context, filter domain.TransactionFilter) ([]byte, string, error) {
	if err := s.requireStore(); err != nil {
		return nil, "", err
	}
	if filter.Direction != "" {
		dir, err := parseDirection(filter.Direction, false)
		if err != nil {
			return nil, "", err
		}
		filter.Direction = string(dir)
	}
	items, err := s.store.ListAllTransactionsForExport(ctx, filter, s.Location())
	if err != nil {
		return nil, "", err
	}

	loc := s.Location()
	var buf bytes.Buffer
	// UTF-8 BOM for Excel / Numbers compatibility
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(&buf)
	if err := w.Write([]string{
		"ID", "交易时间", "收支类型", "分类", "金额(CNY)", "账户", "来源", "关联旅行", "备注", "原币金额", "原币币种",
	}); err != nil {
		return nil, "", err
	}

	for _, item := range items {
		dirLabel := "支出"
		if item.Direction == domain.DirectionIncome {
			dirLabel = "收入"
		}
		srcLabel := "普通流水"
		if item.SourceType == domain.SourceTripSettlement {
			srcLabel = "旅行结账"
		}
		foreignAmt := ""
		if item.ForeignAmount != nil {
			foreignAmt = *item.ForeignAmount
		}
		foreignCur := ""
		if item.ForeignCurrency != nil {
			foreignCur = *item.ForeignCurrency
		}
		catLabel := strings.TrimSpace(item.CategoryEmoji + item.CategoryName)
		if err := w.Write([]string{
			strconv.FormatInt(item.ID, 10),
			item.OccurredAt.In(loc).Format("2006-01-02 15:04:05"),
			dirLabel,
			catLabel,
			item.AmountCNY,
			item.AccountName,
			srcLabel,
			item.TripName,
			item.Note,
			foreignAmt,
			foreignCur,
		}); err != nil {
			return nil, "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}

	suffix := s.Now().Format("20060102")
	if filter.Year > 0 && filter.Month >= 1 && filter.Month <= 12 {
		suffix = fmt.Sprintf("%04d-%02d", filter.Year, filter.Month)
	} else if filter.Year > 0 {
		suffix = fmt.Sprintf("%04d", filter.Year)
	}
	filename := fmt.Sprintf("kakeibo-transactions-%s.csv", suffix)
	return buf.Bytes(), filename, nil
}

func (s *Service) ExportFullBackup(ctx context.Context) (domain.FullBackupExport, string, error) {
	if err := s.requireStore(); err != nil {
		return domain.FullBackupExport{}, "", err
	}
	info := s.VersionInfo()
	backup, err := s.store.ExportFullBackup(ctx, info.Version, info.Timezone, s.Location())
	if err != nil {
		return domain.FullBackupExport{}, "", err
	}
	filename := fmt.Sprintf("kakeibo-backup-%s.json", s.Now().Format("20060102"))
	return backup, filename, nil
}

// ParseDateRange parses optional YYYY-MM-DD startDate/endDate query params into
// half-open [start, end) timestamps in the configured timezone.
func (s *Service) ParseDateRange(startDateStr string, endDateStr string) (*time.Time, *time.Time, error) {
	loc := s.Location()
	var startPtr, endPtr *time.Time
	if raw := domain.CleanText(startDateStr); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: startDate 必须为 YYYY-MM-DD", domain.ErrBadRequest)
		}
		t := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, loc)
		startPtr = &t
	}
	if raw := domain.CleanText(endDateStr); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: endDate 必须为 YYYY-MM-DD", domain.ErrBadRequest)
		}
		// Inclusive endDate -> exclusive next day 00:00:00 in local TZ.
		t := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
		endPtr = &t
	}
	return startPtr, endPtr, nil
}
