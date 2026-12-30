package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"kakeibo/backend/internal/domain"
)

type RecurringRuleRequest struct {
	domain.MonthlySchedule
	TransactionFields
	IsActive *bool `json:"isActive"`
}

func (s *Service) ListRecurringRules(ctx context.Context) ([]domain.RecurringRule, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	return s.store.ListRecurringRules(ctx, s.Location())
}

func (s *Service) SaveRecurringRule(ctx context.Context, id int64, req RecurringRuleRequest) (domain.RecurringRule, error) {
	if err := s.requireStore(); err != nil {
		return domain.RecurringRule{}, err
	}
	if err := req.MonthlySchedule.Validate(); err != nil {
		return domain.RecurringRule{}, err
	}
	fields, err := s.transactionFields(ctx, req.TransactionFields)
	if err != nil {
		return domain.RecurringRule{}, err
	}
	now := s.Now()
	saved, err := s.store.SaveRecurringRule(ctx, domain.RecurringRule{
		ID: id, MonthlySchedule: req.MonthlySchedule,
		Direction: fields.Direction, CategoryID: fields.CategoryID,
		AccountID: *fields.AccountID, AmountCNY: fields.AmountCNY, FeeCNY: fields.FeeCNY, Note: fields.Note,
		ForeignAmount: fields.ForeignAmount, ForeignCurrency: fields.ForeignCurrency,
		IsActive: req.IsActive == nil || *req.IsActive,
	}, now)
	if err != nil {
		return domain.RecurringRule{}, err
	}
	action, verb := "update", "更新"
	if id == 0 {
		action, verb = "create", "新增"
	}
	s.logRecurringRule(ctx, saved, action, verb)

	// A rule can be created during the very minute it is due. Wake the worker
	// now instead of making the HTTP request perform any accounting.
	if saved.NextRunAt != nil && !saved.NextRunAt.After(s.Now()) {
		select {
		case s.recurringWake <- struct{}{}:
		default:
		}
	}
	return saved, nil
}

func (s *Service) DeleteRecurringRule(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	r, err := s.store.DeleteRecurringRule(ctx, id, s.Location())
	if err != nil {
		return err
	}
	s.logRecurringRule(ctx, r, "delete", "删除")
	return nil
}

func (s *Service) logRecurringRule(ctx context.Context, r domain.RecurringRule, action, verb string) {
	summary := fmt.Sprintf("%s自动记账 #%d · 每月 %d 日 %s · %s %s", verb, r.ID, r.DayOfMonth,
		r.TimeOfDay, directionLabelCN(r.Direction), formatCNYAmountText(r.AmountCNY))
	if r.Note != "" {
		summary += " · " + r.Note
	}
	if !r.IsActive {
		summary += "（已暂停）"
	}
	s.recordOperationLog(ctx, "recurring_rule."+action, "recurring_rule", &r.ID, summary, r)
}

// ProcessDueRecurring catches up enabled rules through a fixed point in time.
// One failing rule must not prevent another rule from posting or retry in a
// tight loop. Its month stays due until the next scheduler tick.
func (s *Service) ProcessDueRecurring(ctx context.Context) (int, error) {
	if err := s.requireStore(); err != nil {
		return 0, err
	}
	ctx = ensureActorSource(ctx, domain.OperationSourceRecurring)
	now := s.Now()
	total := 0
	failed := make(map[int64]bool)
	var failures []error
	for {
		due, err := s.store.DueRecurringOccurrences(ctx, now)
		if err != nil {
			return total, errors.Join(append(failures, err)...)
		}
		before := total
		for _, item := range due {
			if failed[item.RuleID] {
				continue
			}
			tx, posted, err := s.store.PostRecurringOccurrence(ctx, item)
			if err != nil {
				failed[item.RuleID] = true
				failures = append(failures, fmt.Errorf("rule %d: %w", item.RuleID, err))
				continue
			}
			if posted {
				total++
				s.recordOperationLog(ctx, "transaction.create", "transaction", &tx.ID,
					formatTxAuditSummary("自动记入", tx), txAuditSnapshot(tx, now.Location()))
			}
		}
		if total == before {
			return total, errors.Join(failures...)
		}
	}
}

// RunRecurringScheduler checks at startup, then on wall-clock minute boundaries.
// The database cursor survives restarts and is shared across server replicas.
func (s *Service) RunRecurringScheduler(ctx context.Context) {
	for ctx.Err() == nil {
		next := time.Now().Truncate(time.Minute).Add(time.Minute)
		batch, cancel := context.WithTimeout(ctx, 45*time.Second)
		_, err := s.ProcessDueRecurring(batch)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("recurring transactions: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.recurringWake:
		case <-time.After(time.Until(next)):
		}
	}
}
