package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
)

const recurringColumns = `
  id, day_of_month, time_of_day, direction, category_id, amount_cny::text,
  fee_cny::numeric(12, 2)::text, account_id, note, foreign_amount::text, foreign_currency, next_month,
  COALESCE(to_char(last_month, 'YYYY-MM'), '')`

func scanRecurringRule(row rowScanner, loc *time.Location) (domain.RecurringRule, error) {
	var r domain.RecurringRule
	var month sql.NullTime
	err := row.Scan(&r.ID, &r.DayOfMonth, &r.TimeOfDay, &r.Direction, &r.CategoryID,
		&r.AmountCNY, &r.FeeCNY, &r.AccountID, &r.Note, &r.ForeignAmount, &r.ForeignCurrency,
		&month, &r.LastRunMonth)
	if errors.Is(err, sql.ErrNoRows) {
		return r, fmt.Errorf("%w: 自动记账规则不存在", domain.ErrNotFound)
	}
	if err != nil {
		return r, err
	}
	if month.Valid {
		r.IsActive = true
		at := r.InMonth(month.Time, loc)
		r.NextRunAt = &at
	}
	return r, nil
}

func (s *Store) ListRecurringRules(ctx context.Context, loc *time.Location) ([]domain.RecurringRule, error) {
	return listRecurringRulesQ(ctx, s.db, loc)
}

func listRecurringRulesQ(ctx context.Context, q querier, loc *time.Location) ([]domain.RecurringRule, error) {
	rows, err := queryRows(ctx, q, `SELECT `+recurringColumns+`
FROM recurring_rules ORDER BY next_month NULLS LAST, day_of_month, time_of_day, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.RecurringRule, 0)
	for rows.Next() {
		r, err := scanRecurringRule(rows, loc)
		if err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// A NULL next_month means paused. Keep last_month even if the corresponding
// transaction was edited or deleted. Resume and edits cannot reset that guard.
func (s *Store) SaveRecurringRule(ctx context.Context, r domain.RecurringRule, now time.Time) (domain.RecurringRule, error) {
	var firstMonth *time.Time
	if r.IsActive {
		month := r.FirstMonth(now)
		firstMonth = &month
	}
	var saved domain.RecurringRule
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		// Serialize rule activation with disabling either of its references.
		var available bool
		err := tx.QueryRowContext(ctx, `
SELECT c.is_active AND a.is_active AND c.direction = $3
FROM categories c CROSS JOIN accounts a
WHERE c.id = $1 AND a.id = $2 FOR SHARE`, r.CategoryID, r.AccountID, r.Direction).Scan(&available)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !available) {
			return fmt.Errorf("%w: 请选择已启用的分类和账户", domain.ErrBadRequest)
		}
		if err != nil {
			return err
		}

		args := []any{r.DayOfMonth, r.TimeOfDay, r.Direction, r.CategoryID, r.AmountCNY,
			defaultZeroCNY(r.FeeCNY), r.AccountID, r.Note, r.ForeignAmount, r.ForeignCurrency, firstMonth}
		query := `INSERT INTO recurring_rules (
  day_of_month, time_of_day, direction, category_id, amount_cny,
  fee_cny, account_id, note, foreign_amount, foreign_currency, next_month
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
		if r.ID != 0 {
			args = append(args, r.ID)
			query = `UPDATE recurring_rules
SET day_of_month = $1, time_of_day = $2, direction = $3, category_id = $4,
    amount_cny = $5, fee_cny = $6, account_id = $7, note = $8, foreign_amount = $9, foreign_currency = $10,
    next_month = CASE WHEN $11::date IS NULL THEN NULL
                      ELSE GREATEST($11::date, (last_month + INTERVAL '1 month')::date) END
WHERE id = $12`
		}
		saved, err = scanRecurringRule(tx.QueryRowContext(ctx, query+" RETURNING "+recurringColumns, args...), now.Location())
		return err
	})
	return saved, err
}

func (s *Store) DeleteRecurringRule(ctx context.Context, id int64, loc *time.Location) (domain.RecurringRule, error) {
	return scanRecurringRule(s.queryRowContext(ctx,
		`DELETE FROM recurring_rules WHERE id = ? RETURNING `+recurringColumns, id), loc)
}

type RecurringOccurrence struct {
	domain.MonthlySchedule
	RuleID int64
	Month  time.Time
	At     time.Time
}

// DueRecurringOccurrences reads only the scheduling fields, never monetary
// details. Each pass returns at most one month per rule to share catch-up work.
func (s *Store) DueRecurringOccurrences(ctx context.Context, now time.Time) ([]RecurringOccurrence, error) {
	rows, err := s.queryContext(ctx, `
SELECT id, day_of_month, time_of_day, next_month FROM recurring_rules
WHERE next_month <= ? ORDER BY next_month, id`, now.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var due []RecurringOccurrence
	for rows.Next() {
		var item RecurringOccurrence
		if err := rows.Scan(&item.RuleID, &item.DayOfMonth, &item.TimeOfDay, &item.Month); err != nil {
			return nil, err
		}
		item.At = item.InMonth(item.Month, now.Location())
		if !item.At.After(now) {
			due = append(due, item)
		}
	}
	return due, rows.Err()
}

// PostRecurringOccurrence atomically claims the month and copies the current
// template. PostgreSQL rechecks the predicate after concurrent updates, so a
// stale worker cannot book a paused, rescheduled or already processed month.
func (s *Store) PostRecurringOccurrence(ctx context.Context, item RecurringOccurrence) (domain.Transaction, bool, error) {
	var created domain.Transaction
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `
WITH due AS (
  UPDATE recurring_rules
  SET last_month = next_month, next_month = (next_month + INTERVAL '1 month')::date
  WHERE id = $1 AND next_month = $2 AND day_of_month = $3 AND time_of_day = $4
  RETURNING *
)
INSERT INTO transactions (
  occurred_at, direction, category_id, amount_cny, fee_cny, account_id, note,
  foreign_amount, foreign_currency, source_type, recurring_rule_id, recurring_month
)
SELECT $5, direction, category_id, amount_cny, fee_cny, account_id, note,
       foreign_amount, foreign_currency, 'recurring', id, last_month
FROM due
RETURNING id`, item.RuleID, item.Month, item.DayOfMonth, item.TimeOfDay, item.At).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		created, err = scanTransaction(tx.QueryRowContext(ctx, transactionSelectColumns+` WHERE t.id = $1`, id))
		return err
	})
	return created, created.ID != 0 && err == nil, err
}
