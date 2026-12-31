package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

func (s *Service) ListOperationLogs(ctx context.Context, filter domain.OperationLogFilter) (domain.OperationLogListResult, error) {
	if err := s.requireStore(); err != nil {
		return domain.OperationLogListResult{}, err
	}
	if src := strings.ToLower(strings.TrimSpace(filter.Source)); src != "" {
		switch domain.OperationSource(src) {
		case domain.OperationSourceWeb, domain.OperationSourceShortcut, domain.OperationSourceImport, domain.OperationSourceRecurring:
			filter.Source = src
		default:
			return domain.OperationLogListResult{}, fmt.Errorf("%w: 无效的操作来源 %q", domain.ErrBadRequest, filter.Source)
		}
	}
	if rt := strings.ToLower(strings.TrimSpace(filter.ResourceType)); rt != "" {
		switch rt {
		case "transaction", "recurring_rule", "trip", "trip_expense", "category", "account", "settings", "api_token", "import", "offramp":
			filter.ResourceType = rt
		default:
			return domain.OperationLogListResult{}, fmt.Errorf("%w: 无效的资源类型 %q", domain.ErrBadRequest, filter.ResourceType)
		}
	}
	return s.store.ListOperationLogs(ctx, filter)
}

func (s *Service) recordOperationLog(
	ctx context.Context,
	action string,
	resourceType string,
	resourceID *int64,
	summary string,
	detail any,
) {
	if s == nil || s.store == nil {
		return
	}
	actor, ok := domain.OperationActorFromContext(ctx)
	if !ok || actor.Source == "" {
		actor.Source = domain.OperationSourceWeb
	}

	var detailJSON json.RawMessage
	if detail != nil {
		raw, err := json.Marshal(detail)
		if err != nil {
			log.Printf("marshal operation log detail failed: action=%s err=%v", action, err)
		} else {
			detailJSON = raw
		}
	}

	if err := s.store.CreateOperationLog(ctx, store.CreateOperationLogInput{
		OccurredAt:     s.Now().UTC(),
		Source:         actor.Source,
		Action:         action,
		ResourceType:   resourceType,
		ResourceID:     resourceID,
		APITokenID:     actor.APITokenID,
		APITokenName:   actor.APITokenName,
		APITokenPrefix: actor.APITokenPrefix,
		Summary:        summary,
		Detail:         detailJSON,
		RemoteAddr:     actor.RemoteAddr,
	}); err != nil {
		log.Printf("record operation log failed: action=%s resource=%s err=%v", action, resourceType, err)
	}
}

func ensureActorSource(ctx context.Context, source domain.OperationSource) context.Context {
	actor, _ := domain.OperationActorFromContext(ctx)
	actor.Source = source
	return domain.WithOperationActor(ctx, actor)
}

func int64Ptr(v int64) *int64 {
	return &v
}

func directionLabelCN(dir domain.Direction) string {
	if dir == domain.DirectionIncome {
		return "收入"
	}
	return "支出"
}

func formatCNYAmountText(raw string) string {
	cents, err := domain.ParseCNYTotalCents(raw)
	if err != nil {
		return "¥" + raw
	}
	return domain.FormatCNYDisplay(cents)
}

func formatEntryMetaParts(amountCNY, feeCNY, accountName string, foreignAmount, foreignCurrency *string) []string {
	parts := make([]string, 0, 3)
	if amtCents, err := domain.ParseCNYCents(amountCNY); err == nil {
		if feePart := formatFeeBreakdownPart(amtCents, feeCNY); feePart != "" {
			parts = append(parts, feePart)
		}
	}
	if accountName != "" {
		parts = append(parts, accountName)
	}
	if foreignAmount != nil && foreignCurrency != nil {
		parts = append(parts, fmt.Sprintf("%s %s", *foreignAmount, *foreignCurrency))
	}
	return parts
}

func buildEntryAuditSnapshot(
	occurredAt time.Time,
	loc *time.Location,
	catEmoji, catName, amountCNY, feeCNY, accountName, note string,
	foreignAmount, foreignCurrency *string,
) map[string]any {
	if loc == nil {
		loc = time.UTC
	}
	snap := map[string]any{
		"occurredAt": occurredAt.In(loc).Format("2006-01-02 15:04:05"),
		"category":   strings.TrimSpace(catEmoji + catName),
		"amountCny":  amountCNY,
		"account":    accountName,
	}
	if feeCents, err := domain.ParseCNYCents(feeCNY); err == nil && feeCents > 0 {
		snap["feeCny"] = domain.FormatCNYCents(feeCents)
		if amtCents, err2 := domain.ParseCNYCents(amountCNY); err2 == nil {
			snap["actualCny"] = domain.FormatCNYCents(amtCents - feeCents)
		}
	}
	if note != "" {
		snap["note"] = note
	}
	if foreignAmount != nil && foreignCurrency != nil {
		snap["foreignAmount"] = *foreignAmount
		snap["foreignCurrency"] = *foreignCurrency
	}
	return snap
}

func formatTxAuditSummary(verb string, tx domain.Transaction) string {
	catLabel := strings.TrimSpace(tx.CategoryEmoji + tx.CategoryName)
	metaParts := formatEntryMetaParts(tx.AmountCNY, tx.FeeCNY, tx.AccountName, tx.ForeignAmount, tx.ForeignCurrency)
	line := fmt.Sprintf("%s%s：%s %s", verb, directionLabelCN(tx.Direction), catLabel, formatCNYAmountText(tx.AmountCNY))
	if len(metaParts) > 0 {
		line += fmt.Sprintf("（%s）", strings.Join(metaParts, " / "))
	}
	if note := strings.TrimSpace(tx.Note); note != "" {
		line += " · " + note
	}
	return line
}

func txAuditSnapshot(tx domain.Transaction, loc *time.Location) map[string]any {
	snap := buildEntryAuditSnapshot(
		tx.OccurredAt, loc, tx.CategoryEmoji, tx.CategoryName,
		tx.AmountCNY, tx.FeeCNY, tx.AccountName, tx.Note,
		tx.ForeignAmount, tx.ForeignCurrency,
	)
	snap["direction"] = string(tx.Direction)
	if tx.SourceType == domain.SourceRecurring {
		snap["recurringRuleId"] = tx.RecurringRuleID
		snap["recurringMonth"] = tx.RecurringMonth
	}
	return snap
}

func formatTripExpenseAuditSummary(verb string, tripName string, exp domain.TripExpense) string {
	catLabel := strings.TrimSpace(exp.CategoryEmoji + exp.CategoryName)
	metaParts := formatEntryMetaParts(exp.AmountCNY, exp.FeeCNY, exp.AccountName, exp.ForeignAmount, exp.ForeignCurrency)
	prefix := fmt.Sprintf("%s旅行明细", verb)
	if strings.TrimSpace(tripName) != "" {
		prefix = fmt.Sprintf("%s旅行明细「%s」", verb, tripName)
	}
	line := fmt.Sprintf("%s：%s %s", prefix, catLabel, formatCNYAmountText(exp.AmountCNY))
	if len(metaParts) > 0 {
		line += fmt.Sprintf("（%s）", strings.Join(metaParts, " / "))
	}
	if note := strings.TrimSpace(exp.Note); note != "" {
		line += " · " + note
	}
	return line
}

func tripExpenseAuditSnapshot(tripName string, exp domain.TripExpense, loc *time.Location) map[string]any {
	snap := buildEntryAuditSnapshot(
		exp.OccurredAt, loc, exp.CategoryEmoji, exp.CategoryName,
		exp.AmountCNY, exp.FeeCNY, exp.AccountName, exp.Note,
		exp.ForeignAmount, exp.ForeignCurrency,
	)
	snap["tripId"] = exp.TripID
	snap["tripName"] = tripName
	return snap
}
