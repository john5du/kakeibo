package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

type IngestTransactionRequest struct {
	OccurredAt      string                  `json:"occurredAt"`
	Direction       string                  `json:"direction"`
	Category        string                  `json:"category"`
	Amount          domain.FlexibleDecimal  `json:"amount"`
	FeeCNY          *domain.FlexibleDecimal `json:"feeCny,omitempty"`
	Account         string                  `json:"account"`
	Note            string                  `json:"note"`
	ForeignAmount   domain.FlexibleDecimal  `json:"foreignAmount"`
	ForeignCurrency string                  `json:"foreignCurrency"`
	IdempotencyKey  string                  `json:"idempotencyKey"`
	IsTrip          domain.IngestTripMode   `json:"isTrip"`
}

type IngestTransactionResult struct {
	IsTrip      bool                `json:"isTrip"`
	Transaction *domain.Transaction `json:"transaction,omitempty"`
	Trip        *domain.TripSummary `json:"trip,omitempty"`
	Expense     *domain.TripExpense `json:"expense,omitempty"`
	Duplicate   bool                `json:"duplicate"`
	Summary     string              `json:"summary"`
}

type IngestAccountFee struct {
	Rate         string `json:"rate"`
	ThresholdCNY string `json:"thresholdCny"`
}

// IngestOptions returns active category labels, active account names, and a
// map of foreign-currency accounts to their default currency codes so Apple
// Shortcuts can stay in sync with Web Settings without exposing ledger data.
type IngestOptions struct {
	BaseCurrency      string                      `json:"baseCurrency"`
	ExpenseCategories []string                    `json:"expenseCategories"`
	IncomeCategories  []string                    `json:"incomeCategories"`
	Accounts          []string                    `json:"accounts"`
	ForeignCurrencies map[string]string           `json:"foreignCurrencies"`
	AccountFees       map[string]IngestAccountFee `json:"accountFees,omitempty"`
}

func (s *Service) GetIngestOptions(ctx context.Context) (IngestOptions, error) {
	if err := s.requireStore(); err != nil {
		return IngestOptions{}, err
	}
	settings, err := s.store.GetSettings(ctx, s.Location())
	if err != nil {
		return IngestOptions{}, err
	}
	baseCurrency := strings.ToUpper(strings.TrimSpace(settings.BaseCurrency))
	if baseCurrency == "" {
		baseCurrency = "CNY"
	}

	expCats, err := s.store.ListCategories(ctx, string(domain.DirectionExpense), false)
	if err != nil {
		return IngestOptions{}, err
	}
	incCats, err := s.store.ListCategories(ctx, string(domain.DirectionIncome), false)
	if err != nil {
		return IngestOptions{}, err
	}
	accounts, err := s.store.ListAccounts(ctx, false)
	if err != nil {
		return IngestOptions{}, err
	}

	out := IngestOptions{
		BaseCurrency:      baseCurrency,
		ExpenseCategories: make([]string, 0, len(expCats)),
		IncomeCategories:  make([]string, 0, len(incCats)),
		Accounts:          make([]string, 0, len(accounts)),
		ForeignCurrencies: make(map[string]string),
		AccountFees:       make(map[string]IngestAccountFee),
	}
	for _, cat := range expCats {
		out.ExpenseCategories = append(out.ExpenseCategories, formatCategoryLabel(cat))
	}
	for _, cat := range incCats {
		out.IncomeCategories = append(out.IncomeCategories, formatCategoryLabel(cat))
	}
	for _, acc := range accounts {
		out.Accounts = append(out.Accounts, acc.Name)
		cur := strings.ToUpper(strings.TrimSpace(acc.DefaultCurrency))
		if cur != "" && cur != baseCurrency {
			out.ForeignCurrencies[acc.Name] = cur
		}
		if acc.FeeEnabled {
			out.AccountFees[acc.Name] = IngestAccountFee{
				Rate:         acc.FeeRate,
				ThresholdCNY: acc.FeeThresholdCNY,
			}
		}
	}
	return out, nil
}

func formatCategoryLabel(cat domain.Category) string {
	emoji := strings.TrimSpace(cat.Emoji)
	name := strings.TrimSpace(cat.Name)
	if emoji == "" {
		return name
	}
	return emoji + name
}

// fingerprint uses only normalized client input. In particular an omitted time
// remains empty across retries, regardless of the server clock or active trip.
func (req IngestTransactionRequest) fingerprint(dir domain.Direction, occurredAt time.Time, cents int64) ([32]byte, error) {
	req.IdempotencyKey = ""
	req.Direction = string(dir)
	req.OccurredAt = domain.CleanText(req.OccurredAt)
	if req.OccurredAt != "" {
		req.OccurredAt = occurredAt.UTC().Format(time.RFC3339Nano)
	}
	req.Category = domain.CleanText(req.Category)
	req.Account = domain.CleanText(req.Account)
	req.Note = domain.CleanText(req.Note)
	req.Amount = domain.FlexibleDecimal(domain.FormatCNYCents(cents))
	if req.FeeCNY != nil {
		rawFee := req.FeeCNY.String()
		var feeCents int64
		if rawFee != "" {
			var err error
			feeCents, err = domain.ParseCNYCents(rawFee)
			if err != nil || feeCents < 0 {
				return [32]byte{}, fmt.Errorf("%w: 手续费格式无效", domain.ErrBadRequest)
			}
		}
		norm := domain.FlexibleDecimal(domain.FormatCNYCents(feeCents))
		req.FeeCNY = &norm
	}
	req.IsTrip = req.IsTrip.Canonical()
	req.ForeignCurrency = strings.ToUpper(domain.CleanText(req.ForeignCurrency))
	if req.ForeignAmount.String() != "" {
		units, err := domain.ParseForeignUnits(req.ForeignAmount.String())
		if err != nil {
			return [32]byte{}, fmt.Errorf("%w: 外币金额格式无效", domain.ErrBadRequest)
		}
		req.ForeignAmount = domain.FlexibleDecimal(domain.FormatForeignUnits(units))
	}
	data, err := json.Marshal(req)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(data), nil
}

// IngestTransaction shares a caller's key space across the main ledger and trips.
func (s *Service) IngestTransaction(ctx context.Context, callerID int64, req IngestTransactionRequest) (IngestTransactionResult, error) {
	if err := s.requireStore(); err != nil {
		return IngestTransactionResult{}, err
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
		return IngestTransactionResult{}, fmt.Errorf("%w: 金额必须为大于 0 的数字（最多 2 位小数，逗号仅用于千分位）", domain.ErrBadRequest)
	}

	key := store.IngestKey{CallerID: callerID, Key: domain.CleanText(req.IdempotencyKey)}
	if key.Key != "" {
		key.RequestHash, err = req.fingerprint(dir, occurredAt, cents)
		if err != nil {
			return IngestTransactionResult{}, err
		}
		receipt, err := s.store.LookupIngest(ctx, key)
		if err != nil {
			return IngestTransactionResult{}, err
		}
		if receipt.Duplicate {
			return s.ingestResult(ctx, receipt)
		}
	}

	tripMode := req.IsTrip.Canonical()
	if tripMode == domain.IngestTripModeTrue && dir != domain.DirectionExpense {
		return IngestTransactionResult{}, fmt.Errorf("%w: 旅行记账仅支持支出，不支持收入", domain.ErrBadRequest)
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

	feeCNY := "0.00"
	if req.FeeCNY != nil {
		feeCNY, err = validateOptionalFee(req.FeeCNY.String(), dir, cents)
		if err != nil {
			return IngestTransactionResult{}, err
		}
	} else if dir == domain.DirectionExpense && acc.FeeEnabled {
		feeCents, _ := domain.CalculateAccountFeeCents(cents, acc.FeeEnabled, acc.FeeRate, acc.FeeThresholdCNY)
		feeCNY = domain.FormatCNYCents(feeCents)
	}

	ctx = ensureActorSource(ctx, domain.OperationSourceShortcut)
	receipt, err := s.store.CreateIngest(ctx, key, tripMode, store.TransactionInput{
		OccurredAt:      occurredAt,
		Direction:       dir,
		CategoryID:      cat.ID,
		AmountCNY:       domain.FormatCNYCents(cents),
		FeeCNY:          feeCNY,
		AccountID:       &acc.ID,
		Note:            domain.CleanText(req.Note),
		ForeignAmount:   foreignAmt,
		ForeignCurrency: foreignCur,
	})
	if err != nil {
		return IngestTransactionResult{}, err
	}
	res, err := s.ingestResult(ctx, receipt)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	if !res.Duplicate {
		loc := s.Location()
		if res.IsTrip && res.Expense != nil {
			tripName := ""
			if res.Trip != nil {
				tripName = res.Trip.Name
			}
			snap := tripExpenseAuditSnapshot(tripName, *res.Expense, loc)
			snap["tripMode"] = string(tripMode)
			s.recordOperationLog(
				ctx,
				"trip_expense.create",
				"trip_expense",
				&res.Expense.ID,
				formatTripExpenseAuditSummary("新增", tripName, *res.Expense),
				snap,
			)
		} else if res.Transaction != nil {
			snap := txAuditSnapshot(*res.Transaction, loc)
			snap["tripMode"] = string(tripMode)
			s.recordOperationLog(
				ctx,
				"transaction.create",
				"transaction",
				&res.Transaction.ID,
				formatTxAuditSummary("新增", *res.Transaction),
				snap,
			)
		}
	}
	return res, nil
}

func (s *Service) ingestResult(ctx context.Context, receipt store.IngestReceipt) (IngestTransactionResult, error) {
	if receipt.ExpenseID != 0 {
		expense, err := s.store.GetTripExpenseByID(ctx, receipt.TripID, receipt.ExpenseID)
		if err != nil {
			return IngestTransactionResult{}, err
		}
		trip, err := s.store.GetTripSummary(ctx, receipt.TripID)
		if err != nil {
			return IngestTransactionResult{}, err
		}
		return IngestTransactionResult{
			IsTrip: true, Trip: &trip, Expense: &expense, Duplicate: receipt.Duplicate,
			Summary: buildTripExpenseIngestSummary(trip, expense),
		}, nil
	}

	tx, err := s.store.GetTransactionByID(ctx, receipt.TransactionID)
	if err != nil {
		return IngestTransactionResult{}, err
	}
	summary, err := s.buildTransactionIngestSummary(ctx, tx)
	if err != nil {
		summary = formatTransactionShortLine(tx)
	}
	return IngestTransactionResult{Transaction: &tx, Duplicate: receipt.Duplicate, Summary: summary}, nil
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

func formatFeeBreakdownPart(totalCents int64, feeRaw string) string {
	feeCents, err := domain.ParseCNYCents(feeRaw)
	if err != nil || feeCents <= 0 || feeCents >= totalCents {
		return ""
	}
	return fmt.Sprintf("实际 %s + 手续费 %s", domain.FormatCNYDisplay(totalCents-feeCents), domain.FormatCNYDisplay(feeCents))
}

func formatTransactionShortLine(tx domain.Transaction) string {
	cents, _ := domain.ParseCNYCents(tx.AmountCNY)
	catLabel := tx.CategoryEmoji + tx.CategoryName
	parts := make([]string, 0, 3)
	if feePart := formatFeeBreakdownPart(cents, tx.FeeCNY); feePart != "" {
		parts = append(parts, feePart)
	}
	if tx.AccountName != "" {
		parts = append(parts, tx.AccountName)
	}
	if tx.ForeignAmount != nil && tx.ForeignCurrency != nil {
		parts = append(parts, fmt.Sprintf("%s %s", *tx.ForeignAmount, *tx.ForeignCurrency))
	}
	if len(parts) > 0 {
		return fmt.Sprintf("已记账：%s %s（%s）", catLabel, domain.FormatCNYDisplay(cents), strings.Join(parts, " / "))
	}
	return fmt.Sprintf("已记账：%s %s", catLabel, domain.FormatCNYDisplay(cents))
}

func buildTripExpenseIngestSummary(trip domain.TripSummary, exp domain.TripExpense) string {
	expCents, _ := domain.ParseCNYCents(exp.AmountCNY)
	tripTotalCents, _ := domain.ParseCNYCents(trip.TotalCNY)
	catLabel := exp.CategoryEmoji + exp.CategoryName
	parts := make([]string, 0, 3)
	if feePart := formatFeeBreakdownPart(expCents, exp.FeeCNY); feePart != "" {
		parts = append(parts, feePart)
	}
	if exp.AccountName != "" {
		parts = append(parts, exp.AccountName)
	}
	if exp.ForeignAmount != nil && exp.ForeignCurrency != nil {
		parts = append(parts, fmt.Sprintf("%s %s", *exp.ForeignAmount, *exp.ForeignCurrency))
	}
	return fmt.Sprintf(
		"已记入旅行「%s」：%s %s（%s）｜本次旅行累计 %s",
		trip.Name,
		catLabel,
		domain.FormatCNYDisplay(expCents),
		strings.Join(parts, " / "),
		domain.FormatCNYDisplay(tripTotalCents),
	)
}

type IngestTripRequest struct {
	Action                string                 `json:"action"`
	Name                  string                 `json:"name"`
	Note                  string                 `json:"note"`
	SplitReimbursementCNY domain.FlexibleDecimal `json:"splitReimbursementCny"`
	SplitNote             string                 `json:"splitNote"`
}

type IngestTripResult struct {
	Action  string              `json:"action"`
	Active  bool                `json:"active"`
	Trip    *domain.TripSummary `json:"trip,omitempty"`
	Summary string              `json:"summary"`
}

// IngestTripControl provides a minimal trip lifecycle endpoint for iOS Shortcuts
// (start / status / settle) scoped to the sole active ongoing trip.
func (s *Service) IngestTripControl(ctx context.Context, req IngestTripRequest) (IngestTripResult, error) {
	if err := s.requireStore(); err != nil {
		return IngestTripResult{}, err
	}
	ctx = ensureActorSource(ctx, domain.OperationSourceShortcut)

	rawAction := strings.ToLower(domain.CleanText(req.Action))
	switch rawAction {
	case "start", "开始", "开始旅行":
		trip, err := s.CreateTrip(ctx, CreateTripRequest{
			Name: req.Name,
			Note: req.Note,
		})
		if err != nil {
			return IngestTripResult{}, err
		}
		return IngestTripResult{
			Action:  "start",
			Active:  true,
			Trip:    &trip,
			Summary: fmt.Sprintf("已开始旅行「%s」；之后的支出将自动记入旅行明细", trip.Name),
		}, nil

	case "", "status", "查看", "查询", "当前", "查看当前旅行":
		active, found, err := s.store.FindOngoingTrip(ctx)
		if err != nil {
			return IngestTripResult{}, err
		}
		if !found {
			return IngestTripResult{
				Action:  "status",
				Active:  false,
				Summary: "当前没有进行中的旅行，记账将写入主账本",
			}, nil
		}
		summary, err := s.store.GetTripSummary(ctx, active.ID)
		if err != nil {
			return IngestTripResult{}, err
		}
		return IngestTripResult{
			Action:  "status",
			Active:  true,
			Trip:    &summary,
			Summary: buildTripStatusSummary(summary),
		}, nil

	case "settle", "end", "结束", "结账", "结束旅行":
		active, found, err := s.store.FindOngoingTrip(ctx)
		if err != nil {
			return IngestTripResult{}, err
		}
		if !found {
			return IngestTripResult{}, fmt.Errorf("%w: 当前没有进行中的旅行，无需结束", domain.ErrBadRequest)
		}

		var settleReq SettleTripRequest
		if req.SplitReimbursementCNY.String() != "" {
			v := req.SplitReimbursementCNY
			settleReq.SplitReimbursementCNY = &v
		}
		if cleaned := domain.CleanText(req.SplitNote); cleaned != "" {
			settleReq.SplitNote = &cleaned
		}
		if cleaned := domain.CleanText(req.Note); cleaned != "" {
			settleReq.Note = &cleaned
		}

		detail, err := s.SettleTrip(ctx, active.ID, settleReq)
		if err != nil {
			return IngestTripResult{}, err
		}
		return IngestTripResult{
			Action:  "settle",
			Active:  false,
			Trip:    &detail.Trip,
			Summary: buildTripSettledSummary(detail.Trip),
		}, nil

	default:
		return IngestTripResult{}, fmt.Errorf("%w: 不支持的旅行操作「%s」，请使用 start / status / settle", domain.ErrBadRequest, domain.CleanText(req.Action))
	}
}

func buildTripStatusSummary(trip domain.TripSummary) string {
	if trip.ExpenseCount == 0 {
		return fmt.Sprintf("当前旅行「%s」：暂未记录消费", trip.Name)
	}
	totalCents, _ := domain.ParseCNYCents(trip.TotalCNY)
	base := fmt.Sprintf("当前旅行「%s」：已记 %d 笔，累计 %s", trip.Name, trip.ExpenseCount, domain.FormatCNYDisplay(totalCents))
	if len(trip.ForeignTotals) == 0 {
		return base
	}
	parts := make([]string, 0, len(trip.ForeignTotals))
	for _, ft := range trip.ForeignTotals {
		parts = append(parts, fmt.Sprintf("%s %s", ft.Amount, ft.Currency))
	}
	return fmt.Sprintf("%s（含 %s）", base, strings.Join(parts, " / "))
}

func buildTripSettledSummary(trip domain.TripSummary) string {
	totalCents, _ := domain.ParseCNYCents(trip.TotalCNY)
	splitCents, _ := domain.ParseCNYCents(trip.SplitReimbursementCNY)
	netCents, _ := domain.ParseCNYCents(trip.NetCNY)
	if splitCents > 0 {
		return fmt.Sprintf(
			"已结束旅行「%s」：总花费 %s，同行分摊返还 %s，实入主账 %s",
			trip.Name,
			domain.FormatCNYDisplay(totalCents),
			domain.FormatCNYDisplay(splitCents),
			domain.FormatCNYDisplay(netCents),
		)
	}
	return fmt.Sprintf(
		"已结束旅行「%s」：共 %d 笔，已入主账 %s",
		trip.Name,
		trip.ExpenseCount,
		domain.FormatCNYDisplay(netCents),
	)
}
