package app

import (
	"context"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

func (s *Service) ListTrips(ctx context.Context) ([]domain.TripSummary, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	return s.store.ListTrips(ctx)
}

func (s *Service) GetTripDetail(ctx context.Context, tripID int64, expenseOrder string) (domain.TripDetail, error) {
	if err := s.requireStore(); err != nil {
		return domain.TripDetail{}, err
	}
	return s.store.GetTripDetail(ctx, tripID, expenseOrder)
}

type CreateTripRequest struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

func (s *Service) CreateTrip(ctx context.Context, req CreateTripRequest) (domain.TripSummary, error) {
	if err := s.requireStore(); err != nil {
		return domain.TripSummary{}, err
	}
	name := domain.CleanText(req.Name)
	if name == "" {
		return domain.TripSummary{}, fmt.Errorf("%w: 旅行名称不能为空", domain.ErrBadRequest)
	}
	created, err := s.store.CreateTrip(ctx, name, domain.CleanText(req.Note))
	if err != nil {
		return domain.TripSummary{}, err
	}
	s.recordOperationLog(
		ctx,
		"trip.create",
		"trip",
		&created.ID,
		fmt.Sprintf("新建旅行「%s」", created.Name),
		map[string]any{
			"name": created.Name,
			"note": created.Note,
		},
	)
	return created, nil
}

type UpdateTripRequest struct {
	Name *string `json:"name"`
	Note *string `json:"note"`
}

func (s *Service) UpdateTrip(ctx context.Context, tripID int64, req UpdateTripRequest) (domain.TripSummary, error) {
	if err := s.requireStore(); err != nil {
		return domain.TripSummary{}, err
	}
	existing, err := s.store.GetTripSummary(ctx, tripID)
	if err != nil {
		return domain.TripSummary{}, err
	}
	name := existing.Name
	if req.Name != nil {
		name = domain.CleanText(*req.Name)
		if name == "" {
			return domain.TripSummary{}, fmt.Errorf("%w: 旅行名称不能为空", domain.ErrBadRequest)
		}
	}
	note := existing.Note
	if req.Note != nil {
		note = domain.CleanText(*req.Note)
	}
	updated, err := s.store.UpdateTrip(ctx, tripID, name, note)
	if err != nil {
		return domain.TripSummary{}, err
	}
	s.recordOperationLog(
		ctx,
		"trip.update",
		"trip",
		&updated.ID,
		fmt.Sprintf("编辑旅行「%s」", updated.Name),
		map[string]any{
			"before": map[string]any{
				"name": existing.Name,
				"note": existing.Note,
			},
			"after": map[string]any{
				"name": updated.Name,
				"note": updated.Note,
			},
		},
	)
	return updated, nil
}

func (s *Service) DeleteTrip(ctx context.Context, tripID int64, force bool) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	existing, err := s.store.GetTripSummary(ctx, tripID)
	if err != nil {
		return err
	}
	if err := s.store.DeleteTrip(ctx, tripID, force); err != nil {
		return err
	}
	summary := fmt.Sprintf("删除旅行「%s」", existing.Name)
	if force && existing.Status == domain.TripStatusSettled {
		summary += "（强制删除，含结账流水）"
	}
	s.recordOperationLog(
		ctx,
		"trip.delete",
		"trip",
		&tripID,
		summary,
		map[string]any{
			"name":         existing.Name,
			"status":       string(existing.Status),
			"expenseCount": existing.ExpenseCount,
			"totalCny":     existing.TotalCNY,
			"force":        force,
		},
	)
	return nil
}

func (s *Service) ListTripExpenses(ctx context.Context, tripID int64, order string) ([]domain.TripExpense, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if _, err := s.store.GetTripSummary(ctx, tripID); err != nil {
		return nil, err
	}
	return s.store.ListTripExpenses(ctx, tripID, order)
}

type CreateTripExpenseRequest struct {
	OccurredAt      string                 `json:"occurredAt"`
	CategoryID      int64                  `json:"categoryId"`
	AmountCNY       domain.FlexibleDecimal `json:"amountCny"`
	AccountID       int64                  `json:"accountId"`
	Note            string                 `json:"note"`
	ForeignAmount   domain.FlexibleDecimal `json:"foreignAmount"`
	ForeignCurrency string                 `json:"foreignCurrency"`
	IdempotencyKey  string                 `json:"idempotencyKey"`
}

func (s *Service) CreateTripExpense(ctx context.Context, tripID int64, req CreateTripExpenseRequest) (domain.TripExpense, bool, error) {
	if err := s.requireStore(); err != nil {
		return domain.TripExpense{}, false, err
	}
	trip, err := s.store.GetTripSummary(ctx, tripID)
	if err != nil {
		return domain.TripExpense{}, false, err
	}
	occurredAt, err := domain.ParseOccurredAt(req.OccurredAt, s.Location(), s.Now())
	if err != nil {
		return domain.TripExpense{}, false, err
	}
	cents, err := domain.ParseCNYCents(req.AmountCNY.String())
	if err != nil || cents <= 0 {
		return domain.TripExpense{}, false, fmt.Errorf("%w: 金额必须为大于 0 的正数（最多 2 位小数）", domain.ErrBadRequest)
	}
	cat, err := s.store.GetCategoryByID(ctx, req.CategoryID)
	if err != nil {
		return domain.TripExpense{}, false, fmt.Errorf("%w: 支出分类不存在", domain.ErrBadRequest)
	}
	if cat.Direction != domain.DirectionExpense {
		return domain.TripExpense{}, false, fmt.Errorf("%w: 旅行明细仅支持支出分类", domain.ErrBadRequest)
	}
	acc, err := s.store.GetAccountByID(ctx, req.AccountID)
	if err != nil {
		return domain.TripExpense{}, false, fmt.Errorf("%w: 账户不存在", domain.ErrBadRequest)
	}
	foreignAmt, foreignCur, err := validateOptionalForeign(req.ForeignAmount.String(), req.ForeignCurrency, acc.DefaultCurrency)
	if err != nil {
		return domain.TripExpense{}, false, err
	}
	var idempPtr *string
	if cleaned := domain.CleanText(req.IdempotencyKey); cleaned != "" {
		idempPtr = &cleaned
	}
	created, duplicate, err := s.store.CreateTripExpense(ctx, store.CreateTripExpenseInput{
		TripID:          tripID,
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
		return domain.TripExpense{}, false, err
	}
	if !duplicate {
		s.recordOperationLog(
			ctx,
			"trip_expense.create",
			"trip_expense",
			&created.ID,
			formatTripExpenseAuditSummary("新增", trip.Name, created),
			tripExpenseAuditSnapshot(trip.Name, created, s.Location()),
		)
	}
	return created, duplicate, nil
}

type UpdateTripExpenseRequest struct {
	OccurredAt      string                 `json:"occurredAt"`
	CategoryID      int64                  `json:"categoryId"`
	AmountCNY       domain.FlexibleDecimal `json:"amountCny"`
	AccountID       int64                  `json:"accountId"`
	Note            string                 `json:"note"`
	ForeignAmount   domain.FlexibleDecimal `json:"foreignAmount"`
	ForeignCurrency string                 `json:"foreignCurrency"`
}

func (s *Service) UpdateTripExpense(ctx context.Context, tripID int64, expenseID int64, req UpdateTripExpenseRequest) (domain.TripExpense, error) {
	if err := s.requireStore(); err != nil {
		return domain.TripExpense{}, err
	}
	occurredAt, err := domain.ParseOccurredAt(req.OccurredAt, s.Location(), s.Now())
	if err != nil {
		return domain.TripExpense{}, err
	}
	cents, err := domain.ParseCNYCents(req.AmountCNY.String())
	if err != nil || cents <= 0 {
		return domain.TripExpense{}, fmt.Errorf("%w: 金额必须为大于 0 的正数（最多 2 位小数）", domain.ErrBadRequest)
	}
	cat, err := s.store.GetCategoryByID(ctx, req.CategoryID)
	if err != nil {
		return domain.TripExpense{}, fmt.Errorf("%w: 支出分类不存在", domain.ErrBadRequest)
	}
	if cat.Direction != domain.DirectionExpense {
		return domain.TripExpense{}, fmt.Errorf("%w: 旅行明细仅支持支出分类", domain.ErrBadRequest)
	}
	acc, err := s.store.GetAccountByID(ctx, req.AccountID)
	if err != nil {
		return domain.TripExpense{}, fmt.Errorf("%w: 账户不存在", domain.ErrBadRequest)
	}
	foreignAmt, foreignCur, err := validateOptionalForeign(req.ForeignAmount.String(), req.ForeignCurrency, acc.DefaultCurrency)
	if err != nil {
		return domain.TripExpense{}, err
	}
	before, err := s.store.GetTripExpenseByID(ctx, tripID, expenseID)
	if err != nil {
		return domain.TripExpense{}, err
	}
	trip, _ := s.store.GetTripSummary(ctx, tripID)
	updated, err := s.store.UpdateTripExpense(ctx, tripID, expenseID, store.UpdateTripExpenseInput{
		OccurredAt:      occurredAt,
		CategoryID:      cat.ID,
		AmountCNY:       domain.FormatCNYCents(cents),
		AccountID:       acc.ID,
		Note:            domain.CleanText(req.Note),
		ForeignAmount:   foreignAmt,
		ForeignCurrency: foreignCur,
	})
	if err != nil {
		return domain.TripExpense{}, err
	}
	loc := s.Location()
	s.recordOperationLog(
		ctx,
		"trip_expense.update",
		"trip_expense",
		&updated.ID,
		formatTripExpenseAuditSummary("编辑", trip.Name, updated),
		map[string]any{
			"tripId":   tripID,
			"tripName": trip.Name,
			"before":   tripExpenseAuditSnapshot(trip.Name, before, loc),
			"after":    tripExpenseAuditSnapshot(trip.Name, updated, loc),
		},
	)
	return updated, nil
}

func (s *Service) DeleteTripExpense(ctx context.Context, tripID int64, expenseID int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	before, err := s.store.GetTripExpenseByID(ctx, tripID, expenseID)
	if err != nil {
		return err
	}
	trip, _ := s.store.GetTripSummary(ctx, tripID)
	if err := s.store.DeleteTripExpense(ctx, tripID, expenseID); err != nil {
		return err
	}
	s.recordOperationLog(
		ctx,
		"trip_expense.delete",
		"trip_expense",
		&expenseID,
		formatTripExpenseAuditSummary("删除", trip.Name, before),
		tripExpenseAuditSnapshot(trip.Name, before, s.Location()),
	)
	return nil
}

type SettleTripRequest struct {
	SplitReimbursementCNY *domain.FlexibleDecimal `json:"splitReimbursementCny"`
	SplitNote             *string                 `json:"splitNote"`
	OccurredAt            *string                 `json:"occurredAt"`
	CategoryID            *int64                  `json:"categoryId"`
	Note                  *string                 `json:"note"`
}

func (s *Service) SettleTrip(ctx context.Context, tripID int64, req SettleTripRequest) (domain.TripDetail, error) {
	if err := s.requireStore(); err != nil {
		return domain.TripDetail{}, err
	}

	in := store.SettleTripInput{
		CategoryID: req.CategoryID,
		Now:        s.Now(),
	}

	if req.SplitReimbursementCNY != nil {
		raw := req.SplitReimbursementCNY.String()
		if raw == "" {
			zero := int64(0)
			in.SplitReimbursementCents = &zero
		} else {
			cents, err := domain.ParseCNYCents(raw)
			if err != nil || cents < 0 {
				return domain.TripDetail{}, fmt.Errorf("%w: 同行分摊返还金额必须为非负数字（最多 2 位小数）", domain.ErrBadRequest)
			}
			in.SplitReimbursementCents = &cents
		}
	}

	if req.SplitNote != nil {
		cleaned := domain.CleanText(*req.SplitNote)
		in.SplitNote = &cleaned
	}

	if req.OccurredAt != nil {
		if cleaned := domain.CleanText(*req.OccurredAt); cleaned != "" {
			parsed, err := domain.ParseOccurredAt(cleaned, s.Location(), s.Now())
			if err != nil {
				return domain.TripDetail{}, err
			}
			in.OccurredAt = &parsed
		}
	}

	if req.Note != nil {
		cleaned := domain.CleanText(*req.Note)
		in.Note = &cleaned
	}

	beforeTrip, _ := s.store.GetTripSummary(ctx, tripID)
	wasSettled := beforeTrip.Status == domain.TripStatusSettled

	detail, err := s.store.SettleTrip(ctx, tripID, in)
	if err != nil {
		return domain.TripDetail{}, err
	}
	verb := "结账旅行"
	if wasSettled {
		verb = "同步更新旅行结账"
	}
	settledAmt := detail.Trip.NetCNY
	if detail.Trip.SettlementAmountCNY != nil {
		settledAmt = *detail.Trip.SettlementAmountCNY
	}
	summary := fmt.Sprintf(
		"%s「%s」：总花费 %s，同行分摊 %s，实入主账 %s",
		verb,
		detail.Trip.Name,
		formatCNYAmountText(detail.Trip.TotalCNY),
		formatCNYAmountText(detail.Trip.SplitReimbursementCNY),
		formatCNYAmountText(settledAmt),
	)
	s.recordOperationLog(
		ctx,
		"trip.settle",
		"trip",
		&tripID,
		summary,
		map[string]any{
			"tripName":                detail.Trip.Name,
			"resync":                  wasSettled,
			"totalCny":                detail.Trip.TotalCNY,
			"splitReimbursementCny":   detail.Trip.SplitReimbursementCNY,
			"splitNote":               detail.Trip.SplitNote,
			"settlementAmountCny":     settledAmt,
			"settlementTransactionId": detail.Trip.SettlementTransactionID,
		},
	)
	return detail, nil
}

func (s *Service) UnsettleTrip(ctx context.Context, tripID int64) (domain.TripDetail, error) {
	if err := s.requireStore(); err != nil {
		return domain.TripDetail{}, err
	}
	beforeTrip, _ := s.store.GetTripSummary(ctx, tripID)
	detail, err := s.store.UnsettleTrip(ctx, tripID)
	if err != nil {
		return domain.TripDetail{}, err
	}
	s.recordOperationLog(
		ctx,
		"trip.unsettle",
		"trip",
		&tripID,
		fmt.Sprintf("撤销旅行结账「%s」（恢复为进行中）", detail.Trip.Name),
		map[string]any{
			"tripName":                        detail.Trip.Name,
			"previousSettlementAmountCny":     beforeTrip.SettlementAmountCNY,
			"previousSettlementTransactionId": beforeTrip.SettlementTransactionID,
		},
	)
	return detail, nil
}

// Keep time import referenced for future extensions if needed.
var _ = time.UTC
