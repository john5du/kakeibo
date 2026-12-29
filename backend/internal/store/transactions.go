package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
)

const transactionSelectColumns = `
SELECT
  t.id,
  t.occurred_at,
  t.direction,
  t.category_id,
  c.name,
  c.emoji,
  c.color,
  t.amount_cny::numeric(12, 2)::text,
  t.account_id,
  COALESCE(a.name, ''),
  t.source_type,
  t.recurring_rule_id,
  COALESCE(to_char(t.recurring_month, 'YYYY-MM'), ''),
  t.trip_id,
  COALESCE(tr.name, ''),
  t.note,
  t.foreign_amount::text,
  t.foreign_currency,
  COALESCE(t.idempotency_key, ir.idempotency_key),
  t.created_at,
  t.updated_at
FROM transactions t
LEFT JOIN ingest_requests ir ON ir.transaction_id = t.id
JOIN categories c ON c.id = t.category_id
LEFT JOIN accounts a ON a.id = t.account_id
LEFT JOIN trips tr ON tr.id = t.trip_id`

func scanTransaction(scanner interface{ Scan(dest ...any) error }) (domain.Transaction, error) {
	var (
		tx         domain.Transaction
		accountID  sql.NullInt64
		tripID     sql.NullInt64
		foreignAmt sql.NullString
		foreignCur sql.NullString
		idempKey   sql.NullString
	)
	if err := scanner.Scan(
		&tx.ID,
		&tx.OccurredAt,
		&tx.Direction,
		&tx.CategoryID,
		&tx.CategoryName,
		&tx.CategoryEmoji,
		&tx.CategoryColor,
		&tx.AmountCNY,
		&accountID,
		&tx.AccountName,
		&tx.SourceType,
		&tx.RecurringRuleID,
		&tx.RecurringMonth,
		&tripID,
		&tx.TripName,
		&tx.Note,
		&foreignAmt,
		&foreignCur,
		&idempKey,
		&tx.CreatedAt,
		&tx.UpdatedAt,
	); err != nil {
		return domain.Transaction{}, err
	}
	if accountID.Valid {
		v := accountID.Int64
		tx.AccountID = &v
	}
	if tripID.Valid {
		v := tripID.Int64
		tx.TripID = &v
	}
	if foreignAmt.Valid {
		if units, err := domain.ParseForeignUnits(foreignAmt.String); err == nil {
			formatted := domain.FormatForeignUnits(units)
			tx.ForeignAmount = &formatted
		} else {
			v := foreignAmt.String
			tx.ForeignAmount = &v
		}
	}
	if foreignCur.Valid {
		v := foreignCur.String
		tx.ForeignCurrency = &v
	}
	if idempKey.Valid {
		v := idempKey.String
		tx.IdempotencyKey = &v
	}
	return tx, nil
}

func buildTransactionWhere(filter domain.TransactionFilter, loc *time.Location) (string, []any) {
	if loc == nil {
		loc = time.UTC
	}
	clauses := []string{"1 = 1"}
	args := make([]any, 0, 8)

	if filter.StartTime != nil {
		clauses = append(clauses, "t.occurred_at >= ?")
		args = append(args, *filter.StartTime)
	} else if filter.Year > 0 {
		if filter.Month >= 1 && filter.Month <= 12 {
			start := time.Date(filter.Year, time.Month(filter.Month), 1, 0, 0, 0, 0, loc)
			end := start.AddDate(0, 1, 0)
			clauses = append(clauses, "t.occurred_at >= ?", "t.occurred_at < ?")
			args = append(args, start, end)
		} else {
			start := time.Date(filter.Year, time.January, 1, 0, 0, 0, 0, loc)
			end := start.AddDate(1, 0, 0)
			clauses = append(clauses, "t.occurred_at >= ?", "t.occurred_at < ?")
			args = append(args, start, end)
		}
	}

	if filter.EndTime != nil {
		clauses = append(clauses, "t.occurred_at < ?")
		args = append(args, *filter.EndTime)
	}

	if filter.Direction != "" {
		clauses = append(clauses, "t.direction = ?")
		args = append(args, filter.Direction)
	}
	if filter.CategoryID > 0 {
		clauses = append(clauses, "t.category_id = ?")
		args = append(args, filter.CategoryID)
	}
	if filter.AccountID > 0 {
		clauses = append(clauses, "t.account_id = ?")
		args = append(args, filter.AccountID)
	}
	if filter.SourceType != "" {
		clauses = append(clauses, "t.source_type = ?")
		args = append(args, filter.SourceType)
	}

	cur := strings.ToUpper(strings.TrimSpace(filter.Currency))
	switch cur {
	case "", "ALL":
		// no filter
	case "FOREIGN":
		clauses = append(clauses, "t.foreign_currency IS NOT NULL")
	case "CNY":
		clauses = append(clauses, "t.foreign_currency IS NULL")
	default:
		clauses = append(clauses, "UPPER(t.foreign_currency) = ?")
		args = append(args, cur)
	}

	if q := domain.CleanText(filter.Query); q != "" {
		clauses = append(clauses, "(t.note ILIKE ? OR c.name ILIKE ? OR COALESCE(tr.name, '') ILIKE ?)")
		pattern := "%" + q + "%"
		args = append(args, pattern, pattern, pattern)
	}

	return strings.Join(clauses, " AND "), args
}

func (s *Store) ListTransactions(ctx context.Context, filter domain.TransactionFilter, loc *time.Location) (domain.TransactionListResult, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 500 {
		pageSize = 500
	}

	whereSQL, whereArgs := buildTransactionWhere(filter, loc)

	var (
		total       int
		incomeText  string
		expenseText string
	)
	summarySQL := `SELECT
  COUNT(1),
  COALESCE(SUM(CASE WHEN t.direction = 'income' THEN t.amount_cny ELSE 0 END), 0)::numeric(14, 2)::text,
  COALESCE(SUM(CASE WHEN t.direction = 'expense' THEN t.amount_cny ELSE 0 END), 0)::numeric(14, 2)::text
FROM transactions t
JOIN categories c ON c.id = t.category_id
LEFT JOIN trips tr ON tr.id = t.trip_id
WHERE ` + whereSQL
	if err := s.queryRowContext(ctx, summarySQL, whereArgs...).Scan(&total, &incomeText, &expenseText); err != nil {
		return domain.TransactionListResult{}, err
	}

	incomeCents, err := domain.ParseCNYCents(incomeText)
	if err != nil {
		return domain.TransactionListResult{}, err
	}
	expenseCents, err := domain.ParseCNYCents(expenseText)
	if err != nil {
		return domain.TransactionListResult{}, err
	}

	foreignSummaries := make([]domain.CurrencySummary, 0)
	curFilter := strings.ToUpper(strings.TrimSpace(filter.Currency))
	if total > 0 && curFilter != "CNY" {
		foreignSummarySQL := `SELECT
  UPPER(t.foreign_currency) AS cur,
  COUNT(1),
  COALESCE(SUM(CASE WHEN t.direction = 'income' THEN t.foreign_amount ELSE 0 END), 0)::numeric(16, 4)::text,
  COALESCE(SUM(CASE WHEN t.direction = 'expense' THEN t.foreign_amount ELSE 0 END), 0)::numeric(16, 4)::text
FROM transactions t
JOIN categories c ON c.id = t.category_id
LEFT JOIN trips tr ON tr.id = t.trip_id
WHERE ` + whereSQL + ` AND t.foreign_currency IS NOT NULL AND t.foreign_amount IS NOT NULL
GROUP BY UPPER(t.foreign_currency)
ORDER BY cur ASC`

		fRows, err := s.queryContext(ctx, foreignSummarySQL, whereArgs...)
		if err != nil {
			return domain.TransactionListResult{}, err
		}
		defer fRows.Close()

		for fRows.Next() {
			var (
				cur         string
				count       int
				fIncomeText string
				fExpText    string
			)
			if err := fRows.Scan(&cur, &count, &fIncomeText, &fExpText); err != nil {
				return domain.TransactionListResult{}, err
			}
			fIncomeUnits, err := domain.ParseForeignTotalUnits(fIncomeText)
			if err != nil {
				return domain.TransactionListResult{}, err
			}
			fExpUnits, err := domain.ParseForeignTotalUnits(fExpText)
			if err != nil {
				return domain.TransactionListResult{}, err
			}
			foreignSummaries = append(foreignSummaries, domain.CurrencySummary{
				Currency: cur,
				Income:   domain.FormatForeignUnits(fIncomeUnits),
				Expense:  domain.FormatForeignUnits(fExpUnits),
				Net:      domain.FormatForeignUnits(fIncomeUnits - fExpUnits),
				Count:    count,
			})
		}
		if err := fRows.Err(); err != nil {
			return domain.TransactionListResult{}, err
		}
	}

	listArgs := append(append([]any{}, whereArgs...), pageSize, (page-1)*pageSize)
	listSQL := transactionSelectColumns + `
WHERE ` + whereSQL + `
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT ? OFFSET ?`

	rows, err := s.queryContext(ctx, listSQL, listArgs...)
	if err != nil {
		return domain.TransactionListResult{}, err
	}
	defer rows.Close()

	items := make([]domain.Transaction, 0, min(pageSize, 64))
	for rows.Next() {
		item, err := scanTransaction(rows)
		if err != nil {
			return domain.TransactionListResult{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return domain.TransactionListResult{}, err
	}

	return domain.TransactionListResult{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		Summary: domain.TransactionSummary{
			IncomeCNY:        domain.FormatCNYCents(incomeCents),
			ExpenseCNY:       domain.FormatCNYCents(expenseCents),
			NetCNY:           domain.FormatCNYCents(incomeCents - expenseCents),
			Count:            total,
			ForeignSummaries: foreignSummaries,
		},
	}, nil
}

func (s *Store) ListAllTransactionsForExport(ctx context.Context, filter domain.TransactionFilter, loc *time.Location) ([]domain.Transaction, error) {
	whereSQL, whereArgs := buildTransactionWhere(filter, loc)
	query := transactionSelectColumns + `
WHERE ` + whereSQL + `
ORDER BY t.occurred_at DESC, t.id DESC`

	rows, err := s.queryContext(ctx, query, whereArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Transaction, 0, 128)
	for rows.Next() {
		item, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetTransactionByID(ctx context.Context, id int64) (domain.Transaction, error) {
	tx, err := scanTransaction(s.queryRowContext(ctx, transactionSelectColumns+` WHERE t.id = ?`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Transaction{}, fmt.Errorf("%w: transaction %d not found", domain.ErrNotFound, id)
		}
		return domain.Transaction{}, err
	}
	return tx, nil
}

func (s *Store) GetTransactionByIdempotencyKey(ctx context.Context, key string) (domain.Transaction, bool, error) {
	tx, err := scanTransaction(s.queryRowContext(ctx, transactionSelectColumns+` WHERE t.idempotency_key = ?`, key))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Transaction{}, false, nil
		}
		return domain.Transaction{}, false, err
	}
	return tx, true, nil
}

type CreateTransactionInput struct {
	OccurredAt      time.Time
	Direction       domain.Direction
	CategoryID      int64
	AmountCNY       string
	AccountID       *int64
	Note            string
	ForeignAmount   *string
	ForeignCurrency *string
	IdempotencyKey  *string
}

func insertTransaction(ctx context.Context, q rowQuerier, in CreateTransactionInput) (int64, error) {
	var id int64
	err := q.QueryRowContext(
		ctx,
		rebind(`INSERT INTO transactions (
  occurred_at, direction, category_id, amount_cny, account_id,
  source_type, trip_id, note, foreign_amount, foreign_currency, idempotency_key
)
VALUES (?, ?, ?, ?::numeric(12, 2), ?, 'normal', NULL, ?, ?::numeric(12, 4), ?, ?)
RETURNING id`),
		in.OccurredAt,
		string(in.Direction),
		in.CategoryID,
		in.AmountCNY,
		nullableInt64(in.AccountID),
		in.Note,
		nullableString(in.ForeignAmount),
		nullableString(in.ForeignCurrency),
		nullableString(in.IdempotencyKey),
	).Scan(&id)
	return id, err
}

// CreateTransaction inserts a normal transaction. If idempotencyKey already
// exists, it returns the existing transaction with duplicate=true.
func (s *Store) CreateTransaction(ctx context.Context, in CreateTransactionInput) (domain.Transaction, bool, error) {
	if in.IdempotencyKey != nil && *in.IdempotencyKey != "" {
		if existing, found, err := s.GetTransactionByIdempotencyKey(ctx, *in.IdempotencyKey); err != nil {
			return domain.Transaction{}, false, err
		} else if found {
			return existing, true, nil
		}
	}

	id, err := insertTransaction(ctx, s.db, in)
	if err != nil {
		// Handle concurrent race on identical idempotency key.
		if in.IdempotencyKey != nil && *in.IdempotencyKey != "" {
			if existing, found, lookupErr := s.GetTransactionByIdempotencyKey(ctx, *in.IdempotencyKey); lookupErr == nil && found {
				return existing, true, nil
			}
		}
		return domain.Transaction{}, false, mapPGError(err, "invalid transaction parameters")
	}

	created, err := s.GetTransactionByID(ctx, id)
	return created, false, err
}

type UpdateTransactionInput struct {
	OccurredAt      time.Time
	Direction       domain.Direction
	CategoryID      int64
	AmountCNY       string
	AccountID       *int64
	Note            string
	ForeignAmount   *string
	ForeignCurrency *string
}

func (s *Store) UpdateTransaction(ctx context.Context, id int64, in UpdateTransactionInput) (domain.Transaction, error) {
	var sourceType string
	if err := s.queryRowContext(ctx, `SELECT source_type FROM transactions WHERE id = ?`, id).Scan(&sourceType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Transaction{}, fmt.Errorf("%w: transaction %d not found", domain.ErrNotFound, id)
		}
		return domain.Transaction{}, err
	}
	if sourceType == string(domain.SourceTripSettlement) {
		return domain.Transaction{}, fmt.Errorf("%w: 请前往对应旅行详情页执行重新结账或撤销结账", domain.ErrProtectedTransaction)
	}

	_, err := s.execContext(
		ctx,
		`UPDATE transactions
SET occurred_at = ?,
    direction = ?,
    category_id = ?,
    amount_cny = ?::numeric(12, 2),
    account_id = ?,
    note = ?,
    foreign_amount = ?::numeric(12, 4),
    foreign_currency = ?,
    updated_at = NOW()
WHERE id = ? AND source_type IN ('normal', 'recurring')`,
		in.OccurredAt,
		string(in.Direction),
		in.CategoryID,
		in.AmountCNY,
		nullableInt64(in.AccountID),
		in.Note,
		nullableString(in.ForeignAmount),
		nullableString(in.ForeignCurrency),
		id,
	)
	if err != nil {
		return domain.Transaction{}, mapPGError(err, "invalid transaction update")
	}
	return s.GetTransactionByID(ctx, id)
}

func (s *Store) DeleteTransaction(ctx context.Context, id int64) error {
	var sourceType string
	if err := s.queryRowContext(ctx, `SELECT source_type FROM transactions WHERE id = ?`, id).Scan(&sourceType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: transaction %d not found", domain.ErrNotFound, id)
		}
		return err
	}
	if sourceType == string(domain.SourceTripSettlement) {
		return fmt.Errorf("%w: 请前往对应旅行详情页执行撤销结账", domain.ErrProtectedTransaction)
	}

	res, err := s.execContext(ctx, `DELETE FROM transactions WHERE id = ? AND source_type IN ('normal', 'recurring')`, id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: transaction %d not found", domain.ErrNotFound, id)
	}
	return nil
}

func (s *Store) NoteSuggestions(ctx context.Context, query string, direction string, categoryID int64, limit int) ([]domain.NoteSuggestion, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	clauses := []string{"trim(note) != ''", "source_type IN ('normal', 'recurring')"}
	args := make([]any, 0, 4)
	if q := domain.CleanText(query); q != "" {
		clauses = append(clauses, "note ILIKE ?")
		args = append(args, "%"+q+"%")
	}
	if direction != "" {
		clauses = append(clauses, "direction = ?")
		args = append(args, direction)
	}
	if categoryID > 0 {
		clauses = append(clauses, "category_id = ?")
		args = append(args, categoryID)
	}
	args = append(args, limit)

	sqlQuery := `SELECT note, COUNT(1) AS cnt
FROM transactions
WHERE ` + strings.Join(clauses, " AND ") + `
GROUP BY note
ORDER BY cnt DESC, MAX(occurred_at) DESC
LIMIT ?`

	rows, err := s.queryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.NoteSuggestion, 0, limit)
	for rows.Next() {
		var item domain.NoteSuggestion
		if err := rows.Scan(&item.Note, &item.Count); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// MonthDirectionTotalCents returns exact total cents in [start, end) for one direction.
func (s *Store) MonthDirectionTotalCents(ctx context.Context, start time.Time, end time.Time, direction domain.Direction) (int64, error) {
	var totalText string
	if err := s.queryRowContext(
		ctx,
		`SELECT COALESCE(SUM(amount_cny), 0)::numeric(14, 2)::text
FROM transactions
WHERE direction = ? AND occurred_at >= ? AND occurred_at < ?`,
		string(direction),
		start,
		end,
	).Scan(&totalText); err != nil {
		return 0, err
	}
	return domain.ParseCNYCents(totalText)
}

func nullableInt64(ptr *int64) any {
	if ptr == nil {
		return nil
	}
	return *ptr
}

func nullableString(ptr *string) any {
	if ptr == nil || *ptr == "" {
		return nil
	}
	return *ptr
}
