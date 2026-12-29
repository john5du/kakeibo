package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
)

type CreateOperationLogInput struct {
	OccurredAt     time.Time
	Source         domain.OperationSource
	Action         string
	ResourceType   string
	ResourceID     *int64
	APITokenID     *int64
	APITokenName   string
	APITokenPrefix string
	Summary        string
	Detail         json.RawMessage
	RemoteAddr     string
}

func (s *Store) CreateOperationLog(ctx context.Context, in CreateOperationLogInput) error {
	occurredAt := in.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	source := in.Source
	if source == "" {
		source = domain.OperationSourceWeb
	}
	detail := in.Detail
	if len(detail) == 0 {
		detail = json.RawMessage(`{}`)
	}

	_, err := s.execContext(
		ctx,
		`INSERT INTO operation_logs (
  occurred_at, source, action, resource_type, resource_id,
  api_token_id, api_token_name, api_token_prefix, summary, detail, remote_addr
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?)`,
		occurredAt,
		string(source),
		strings.TrimSpace(in.Action),
		strings.TrimSpace(in.ResourceType),
		nullableInt64(in.ResourceID),
		nullableInt64(in.APITokenID),
		strings.TrimSpace(in.APITokenName),
		strings.TrimSpace(in.APITokenPrefix),
		strings.TrimSpace(in.Summary),
		string(detail),
		strings.TrimSpace(in.RemoteAddr),
	)
	return err
}

func buildOperationLogWhere(filter domain.OperationLogFilter) (string, []any) {
	clauses := []string{"1 = 1"}
	args := make([]any, 0, 8)

	if src := strings.ToLower(strings.TrimSpace(filter.Source)); src != "" {
		clauses = append(clauses, "source = ?")
		args = append(args, src)
	}
	if rt := strings.ToLower(strings.TrimSpace(filter.ResourceType)); rt != "" {
		clauses = append(clauses, "resource_type = ?")
		args = append(args, rt)
	}
	if act := strings.ToLower(strings.TrimSpace(filter.Action)); act != "" {
		clauses = append(clauses, "action = ?")
		args = append(args, act)
	}
	if filter.StartTime != nil {
		clauses = append(clauses, "occurred_at >= ?")
		args = append(args, *filter.StartTime)
	}
	if filter.EndTime != nil {
		clauses = append(clauses, "occurred_at < ?")
		args = append(args, *filter.EndTime)
	}
	if q := domain.CleanText(filter.Query); q != "" {
		clauses = append(clauses, "(summary ILIKE ? OR api_token_name ILIKE ? OR api_token_prefix ILIKE ? OR action ILIKE ? OR remote_addr ILIKE ?)")
		pattern := "%" + q + "%"
		args = append(args, pattern, pattern, pattern, pattern, pattern)
	}

	return strings.Join(clauses, " AND "), args
}

func (s *Store) ListOperationLogs(ctx context.Context, filter domain.OperationLogFilter) (domain.OperationLogListResult, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}

	whereSQL, whereArgs := buildOperationLogWhere(filter)

	var total int
	if err := s.queryRowContext(
		ctx,
		`SELECT COUNT(1) FROM operation_logs WHERE `+whereSQL,
		whereArgs...,
	).Scan(&total); err != nil {
		return domain.OperationLogListResult{}, err
	}

	listArgs := append(append([]any{}, whereArgs...), pageSize, (page-1)*pageSize)
	rows, err := s.queryContext(
		ctx,
		`SELECT
  id, occurred_at, source, action, resource_type, resource_id,
  api_token_id, api_token_name, api_token_prefix, summary, detail::text, remote_addr
FROM operation_logs
WHERE `+whereSQL+`
ORDER BY occurred_at DESC, id DESC
LIMIT ? OFFSET ?`,
		listArgs...,
	)
	if err != nil {
		return domain.OperationLogListResult{}, err
	}
	defer rows.Close()

	items := make([]domain.OperationLog, 0, min(pageSize, 64))
	for rows.Next() {
		var (
			item       domain.OperationLog
			resourceID sql.NullInt64
			tokenID    sql.NullInt64
			detailText string
		)
		if err := rows.Scan(
			&item.ID,
			&item.OccurredAt,
			&item.Source,
			&item.Action,
			&item.ResourceType,
			&resourceID,
			&tokenID,
			&item.APITokenName,
			&item.APITokenPrefix,
			&item.Summary,
			&detailText,
			&item.RemoteAddr,
		); err != nil {
			return domain.OperationLogListResult{}, err
		}
		if resourceID.Valid {
			v := resourceID.Int64
			item.ResourceID = &v
		}
		if tokenID.Valid {
			v := tokenID.Int64
			item.APITokenID = &v
		}
		trimmedDetail := strings.TrimSpace(detailText)
		if trimmedDetail != "" && trimmedDetail != "{}" {
			item.Detail = json.RawMessage(trimmedDetail)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return domain.OperationLogListResult{}, err
	}

	return domain.OperationLogListResult{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}
