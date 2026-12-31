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
  t.fee_cny::numeric(12, 2)::text,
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

func formatForeignAmount(raw string) string {
	units, err := domain.ParseForeignUnits(raw)
	if err != nil {
		return raw
	}
	return domain.FormatForeignUnits(units)
}

func scanTransaction(scanner rowScanner) (domain.Transaction, error) {
	var tx domain.Transaction
	if err := scanner.Scan(
		&tx.ID,
		&tx.OccurredAt,
		&tx.Direction,
		&tx.CategoryID,
		&tx.CategoryName,
		&tx.CategoryEmoji,
		&tx.CategoryColor,
		&tx.AmountCNY,
		&tx.FeeCNY,
		&tx.AccountID,
		&tx.AccountName,
		&tx.SourceType,
		&tx.RecurringRuleID,
		&tx.RecurringMonth,
		&tx.TripID,
		&tx.TripName,
		&tx.Note,
		&tx.ForeignAmount,
		&tx.ForeignCurrency,
		&tx.IdempotencyKey,
		&tx.CreatedAt,
		&tx.UpdatedAt,
	); err != nil {
		return domain.Transaction{}, err
	}
	if tx.ForeignAmount != nil {
		*tx.ForeignAmount = formatForeignAmount(*tx.ForeignAmount)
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
		clauses = append(clauses, `(t.note ILIKE ? ESCAPE '\' OR c.name ILIKE ? ESCAPE '\' OR COALESCE(tr.name, '') ILIKE ? ESCAPE '\')`)
		pattern := "%" + escapeLikePattern(q) + "%"
		args = append(args, pattern, pattern, pattern)
	}

	return strings.Join(clauses, " AND "), args
}

func (s *Store) ListTransactions(ctx context.Context, filter domain.TransactionFilter, loc *time.Location) (domain.TransactionListResult, error) {
	whereSQL, args := buildTransactionWhere(filter, loc)
	return readSnapshot(ctx, s, func(q querier) (domain.TransactionListResult, error) {
		summary, err := transactionSummary(ctx, q, whereSQL, args)
		if err != nil {
			return domain.TransactionListResult{}, err
		}
		page, size, offset := pageBounds(filter.Page, filter.PageSize, 500, summary.Count)
		items := []domain.Transaction{}
		if offset < summary.Count {
			items, err = listTransactions(ctx, q, whereSQL, args, size, offset)
			if err != nil {
				return domain.TransactionListResult{}, err
			}
		}
		return domain.TransactionListResult{
			Items: items, Total: summary.Count, Page: page, PageSize: size, Summary: summary,
		}, nil
	})
}

// Group once, including domestic entries, so CNY and foreign totals are
// computed over the same filtered rows and never depend on the current page.
func transactionSummary(ctx context.Context, q querier, whereSQL string, args []any) (domain.TransactionSummary, error) {
	rows, err := queryRows(ctx, q, `WITH filtered AS (
  SELECT t.direction, t.amount_cny, t.foreign_amount, UPPER(t.foreign_currency) AS currency
  FROM transactions t
  JOIN categories c ON c.id = t.category_id
  LEFT JOIN trips tr ON tr.id = t.trip_id
  WHERE `+whereSQL+`
)
SELECT currency,`+ledgerTotalsSQL+`,
  (COALESCE(SUM(foreign_amount) FILTER (WHERE direction = 'income'), 0) * 10000)::bigint,
  (COALESCE(SUM(foreign_amount) FILTER (WHERE direction = 'expense'), 0) * 10000)::bigint
FROM filtered
GROUP BY currency
ORDER BY currency`, args...)
	if err != nil {
		return domain.TransactionSummary{}, err
	}
	defer rows.Close()
	var total ledgerTotals
	foreign := []domain.CurrencySummary{}
	for rows.Next() {
		var currency *string
		var group ledgerTotals
		var incomeUnits, expenseUnits int64
		if err := rows.Scan(&currency, &group.income, &group.expense, &group.count, &incomeUnits, &expenseUnits); err != nil {
			return domain.TransactionSummary{}, err
		}
		if err := total.add(group); err != nil {
			return domain.TransactionSummary{}, err
		}
		if currency != nil {
			foreign = append(foreign, domain.CurrencySummary{
				Currency: *currency, Count: group.count,
				Income:  domain.FormatForeignUnits(incomeUnits),
				Expense: domain.FormatForeignUnits(expenseUnits),
				Net:     domain.FormatForeignUnits(incomeUnits - expenseUnits),
			})
		}
	}
	if err := rows.Err(); err != nil {
		return domain.TransactionSummary{}, err
	}
	return domain.TransactionSummary{
		IncomeCNY:  domain.FormatCNYCents(total.income),
		ExpenseCNY: domain.FormatCNYCents(total.expense),
		NetCNY:     domain.FormatCNYCents(total.income - total.expense),
		Count:      total.count, ForeignSummaries: foreign,
	}, nil
}

func (s *Store) ListAllTransactionsForExport(ctx context.Context, filter domain.TransactionFilter, loc *time.Location) ([]domain.Transaction, error) {
	return listAllTransactionsForExportQ(ctx, s.db, filter, loc)
}

func listAllTransactionsForExportQ(ctx context.Context, q querier, filter domain.TransactionFilter, loc *time.Location) ([]domain.Transaction, error) {
	whereSQL, args := buildTransactionWhere(filter, loc)
	return listTransactions(ctx, q, whereSQL, args, 0, 0)
}

func listTransactions(ctx context.Context, q querier, whereSQL string, args []any, limit, offset int) ([]domain.Transaction, error) {
	query := transactionSelectColumns + `
WHERE ` + whereSQL + `
ORDER BY t.occurred_at DESC, t.id DESC`
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, limit, offset)
	}
	rows, err := queryRows(ctx, q, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Transaction, 0, 64)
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
	return getTransactionByID(ctx, s.db, id)
}

func getTransactionByID(ctx context.Context, q querier, id int64) (domain.Transaction, error) {
	tx, err := scanTransaction(queryRow(ctx, q, transactionSelectColumns+` WHERE t.id = ?`, id))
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

type TransactionInput struct {
	OccurredAt      time.Time
	Direction       domain.Direction
	CategoryID      int64
	AmountCNY       string
	FeeCNY          string
	AccountID       *int64
	Note            string
	ForeignAmount   *string
	ForeignCurrency *string
}

func insertTransaction(ctx context.Context, q querier, in TransactionInput, idempotencyKey string) (int64, error) {
	var id int64
	err := q.QueryRowContext(
		ctx,
		rebind(`INSERT INTO transactions (
  occurred_at, direction, category_id, amount_cny, fee_cny, account_id,
  source_type, trip_id, note, foreign_amount, foreign_currency, idempotency_key
)
VALUES (?, ?, ?, ?::numeric(12, 2), ?::numeric(12, 2), ?, 'normal', NULL, ?, ?::numeric(12, 4), ?, NULLIF(?, ''))
RETURNING id`),
		in.OccurredAt,
		string(in.Direction),
		in.CategoryID,
		in.AmountCNY,
		defaultZeroCNY(in.FeeCNY),
		in.AccountID,
		in.Note,
		nullableStringArg(in.ForeignAmount),
		nullableStringArg(in.ForeignCurrency),
		idempotencyKey,
	).Scan(&id)
	return id, err
}

// CreateTransaction inserts a normal transaction. If idempotencyKey already
// exists, it returns the existing transaction with duplicate=true.
func (s *Store) CreateTransaction(ctx context.Context, in TransactionInput, idempotencyKey string) (domain.Transaction, bool, error) {
	if idempotencyKey != "" {
		if existing, found, err := s.GetTransactionByIdempotencyKey(ctx, idempotencyKey); err != nil {
			return domain.Transaction{}, false, err
		} else if found {
			return existing, true, nil
		}
	}

	id, err := insertTransaction(ctx, s.db, in, idempotencyKey)
	if err != nil {
		// Handle concurrent race on identical idempotency key.
		if idempotencyKey != "" {
			if existing, found, lookupErr := s.GetTransactionByIdempotencyKey(ctx, idempotencyKey); lookupErr == nil && found {
				return existing, true, nil
			}
		}
		return domain.Transaction{}, false, mapPGError(err, "invalid transaction parameters")
	}

	created, err := s.GetTransactionByID(ctx, id)
	return created, false, err
}

func (s *Store) UpdateTransaction(ctx context.Context, id int64, in TransactionInput) (domain.Transaction, error) {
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
    fee_cny = ?::numeric(12, 2),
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
		defaultZeroCNY(in.FeeCNY),
		in.AccountID,
		in.Note,
		nullableStringArg(in.ForeignAmount),
		nullableStringArg(in.ForeignCurrency),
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
		clauses = append(clauses, `note ILIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLikePattern(q)+"%")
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
	var cents int64
	if err := s.queryRowContext(
		ctx,
		`SELECT (COALESCE(SUM(amount_cny), 0) * 100)::bigint
FROM transactions
WHERE direction = ? AND occurred_at >= ? AND occurred_at < ?`,
		string(direction),
		start,
		end,
	).Scan(&cents); err != nil {
		return 0, err
	}
	return cents, nil
}

func defaultZeroCNY(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "0.00"
	}
	return cleaned
}
