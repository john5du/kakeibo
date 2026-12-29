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

const tripExpenseSelectColumns = `
SELECT
  e.id,
  e.trip_id,
  e.occurred_at,
  e.category_id,
  c.name,
  c.emoji,
  c.color,
  e.amount_cny::numeric(12, 2)::text,
  e.account_id,
  a.name,
  e.note,
  e.foreign_amount::text,
  e.foreign_currency,
  COALESCE(e.idempotency_key, ir.idempotency_key),
  e.created_at,
  e.updated_at
FROM trip_expenses e
LEFT JOIN ingest_requests ir ON ir.trip_expense_id = e.id
JOIN categories c ON c.id = e.category_id
JOIN accounts a ON a.id = e.account_id`

func scanTripExpense(scanner interface{ Scan(dest ...any) error }) (domain.TripExpense, error) {
	var (
		item       domain.TripExpense
		foreignAmt sql.NullString
		foreignCur sql.NullString
		idempKey   sql.NullString
	)
	if err := scanner.Scan(
		&item.ID,
		&item.TripID,
		&item.OccurredAt,
		&item.CategoryID,
		&item.CategoryName,
		&item.CategoryEmoji,
		&item.CategoryColor,
		&item.AmountCNY,
		&item.AccountID,
		&item.AccountName,
		&item.Note,
		&foreignAmt,
		&foreignCur,
		&idempKey,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return domain.TripExpense{}, err
	}
	if foreignAmt.Valid {
		if units, err := domain.ParseForeignUnits(foreignAmt.String); err == nil {
			v := domain.FormatForeignUnits(units)
			item.ForeignAmount = &v
		} else {
			v := foreignAmt.String
			item.ForeignAmount = &v
		}
	}
	if foreignCur.Valid {
		v := foreignCur.String
		item.ForeignCurrency = &v
	}
	if idempKey.Valid {
		v := idempKey.String
		item.IdempotencyKey = &v
	}
	return item, nil
}

func scanTripSummaryRow(scanner interface{ Scan(dest ...any) error }) (domain.TripSummary, error) {
	var (
		item           domain.TripSummary
		splitText      string
		settlementAmt  sql.NullString
		settlementTxID sql.NullInt64
		settledAt      sql.NullTime
		firstExpenseAt sql.NullTime
		lastExpenseAt  sql.NullTime
		totalText      string
	)
	if err := scanner.Scan(
		&item.ID,
		&item.Name,
		&item.Status,
		&item.Note,
		&splitText,
		&item.SplitNote,
		&settlementAmt,
		&settlementTxID,
		&settledAt,
		&item.CreatedAt,
		&firstExpenseAt,
		&lastExpenseAt,
		&item.ExpenseCount,
		&totalText,
	); err != nil {
		return domain.TripSummary{}, err
	}

	splitCents, err := domain.ParseCNYCents(splitText)
	if err != nil {
		return domain.TripSummary{}, err
	}
	totalCents, err := domain.ParseCNYCents(totalText)
	if err != nil {
		return domain.TripSummary{}, err
	}
	item.SplitReimbursementCNY = domain.FormatCNYCents(splitCents)
	item.TotalCNY = domain.FormatCNYCents(totalCents)
	netCents := totalCents - splitCents
	item.NetCNY = domain.FormatCNYCents(netCents)
	item.ForeignTotals = []domain.CurrencyTotal{}

	if settlementAmt.Valid {
		if sc, err := domain.ParseCNYCents(settlementAmt.String); err == nil {
			v := domain.FormatCNYCents(sc)
			item.SettlementAmountCNY = &v
		} else {
			v := settlementAmt.String
			item.SettlementAmountCNY = &v
		}
	}
	if settlementTxID.Valid {
		v := settlementTxID.Int64
		item.SettlementTransactionID = &v
	}
	if settledAt.Valid {
		t := settledAt.Time
		item.SettledAt = &t
	}
	if firstExpenseAt.Valid {
		t := firstExpenseAt.Time
		item.FirstExpenseAt = &t
	}
	if lastExpenseAt.Valid {
		t := lastExpenseAt.Time
		item.LastExpenseAt = &t
	}

	if item.Status == domain.TripStatusSettled {
		if item.SettlementAmountCNY == nil || *item.SettlementAmountCNY != item.NetCNY {
			item.NeedsResync = true
		}
	}

	return item, nil
}

const tripSummaryBaseQuery = `
SELECT
  tr.id,
  tr.name,
  tr.status,
  tr.note,
  tr.split_reimbursement_cny::numeric(12, 2)::text,
  tr.split_note,
  tr.settlement_amount_cny::numeric(12, 2)::text,
  tr.settlement_transaction_id,
  tr.settled_at,
  tr.created_at,
  agg.first_expense_at,
  agg.last_expense_at,
  COALESCE(agg.expense_count, 0),
  COALESCE(agg.total_cny, 0)::numeric(14, 2)::text
FROM trips tr
LEFT JOIN (
  SELECT
    trip_id,
    MIN(occurred_at) AS first_expense_at,
    MAX(occurred_at) AS last_expense_at,
    COUNT(1) AS expense_count,
    COALESCE(SUM(amount_cny), 0) AS total_cny
  FROM trip_expenses
  GROUP BY trip_id
) agg ON agg.trip_id = tr.id`

func (s *Store) ListTrips(ctx context.Context) ([]domain.TripSummary, error) {
	rows, err := s.queryContext(
		ctx,
		tripSummaryBaseQuery+`
ORDER BY
  CASE WHEN tr.status = 'ongoing' THEN 0 ELSE 1 END ASC,
  COALESCE(agg.last_expense_at, tr.created_at) DESC,
  tr.id DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TripSummary, 0, 16)
	indexByID := make(map[int64]int)
	for rows.Next() {
		item, err := scanTripSummaryRow(rows)
		if err != nil {
			return nil, err
		}
		indexByID[item.ID] = len(items)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Populate foreign currency totals across all trips in one query.
	fRows, err := s.queryContext(
		ctx,
		`SELECT trip_id, UPPER(foreign_currency) AS cur, SUM(foreign_amount)::numeric(14, 4)::text
FROM trip_expenses
WHERE foreign_currency IS NOT NULL AND foreign_amount IS NOT NULL
GROUP BY trip_id, UPPER(foreign_currency)
ORDER BY trip_id ASC, cur ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer fRows.Close()

	for fRows.Next() {
		var (
			tripID  int64
			cur     string
			amtText string
		)
		if err := fRows.Scan(&tripID, &cur, &amtText); err != nil {
			return nil, err
		}
		idx, ok := indexByID[tripID]
		if !ok {
			continue
		}
		amt := amtText
		if units, err := domain.ParseForeignUnits(amtText); err == nil {
			amt = domain.FormatForeignUnits(units)
		}
		items[idx].ForeignTotals = append(items[idx].ForeignTotals, domain.CurrencyTotal{
			Currency: cur,
			Amount:   amt,
		})
	}
	if err := fRows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (s *Store) GetTripSummary(ctx context.Context, tripID int64) (domain.TripSummary, error) {
	item, err := scanTripSummaryRow(s.queryRowContext(ctx, tripSummaryBaseQuery+` WHERE tr.id = ?`, tripID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TripSummary{}, fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
		}
		return domain.TripSummary{}, err
	}

	fRows, err := s.queryContext(
		ctx,
		`SELECT UPPER(foreign_currency) AS cur, SUM(foreign_amount)::numeric(14, 4)::text
FROM trip_expenses
WHERE trip_id = ? AND foreign_currency IS NOT NULL AND foreign_amount IS NOT NULL
GROUP BY UPPER(foreign_currency)
ORDER BY cur ASC`,
		tripID,
	)
	if err != nil {
		return domain.TripSummary{}, err
	}
	defer fRows.Close()

	for fRows.Next() {
		var cur, amtText string
		if err := fRows.Scan(&cur, &amtText); err != nil {
			return domain.TripSummary{}, err
		}
		amt := amtText
		if units, err := domain.ParseForeignUnits(amtText); err == nil {
			amt = domain.FormatForeignUnits(units)
		}
		item.ForeignTotals = append(item.ForeignTotals, domain.CurrencyTotal{
			Currency: cur,
			Amount:   amt,
		})
	}
	if err := fRows.Err(); err != nil {
		return domain.TripSummary{}, err
	}
	return item, nil
}

func (s *Store) GetTripDetail(ctx context.Context, tripID int64, expenseOrder string) (domain.TripDetail, error) {
	summary, err := s.GetTripSummary(ctx, tripID)
	if err != nil {
		return domain.TripDetail{}, err
	}
	totalCents, err := domain.ParseCNYCents(summary.TotalCNY)
	if err != nil {
		return domain.TripDetail{}, err
	}

	// Category breakdown
	catRows, err := s.queryContext(
		ctx,
		`SELECT
  c.id,
  c.name,
  c.emoji,
  c.color,
  COALESCE(SUM(e.amount_cny), 0)::numeric(14, 2)::text,
  COUNT(1)
FROM trip_expenses e
JOIN categories c ON c.id = e.category_id
WHERE e.trip_id = ?
GROUP BY c.id, c.name, c.emoji, c.color, c.sort_order
ORDER BY SUM(e.amount_cny) DESC, c.sort_order ASC, c.id ASC`,
		tripID,
	)
	if err != nil {
		return domain.TripDetail{}, err
	}
	defer catRows.Close()

	catBreakdown := make([]domain.TripCategoryBreakdown, 0, 8)
	for catRows.Next() {
		var (
			row     domain.TripCategoryBreakdown
			amtText string
		)
		if err := catRows.Scan(&row.CategoryID, &row.CategoryName, &row.CategoryEmoji, &row.CategoryColor, &amtText, &row.Count); err != nil {
			return domain.TripDetail{}, err
		}
		cents, err := domain.ParseCNYCents(amtText)
		if err != nil {
			return domain.TripDetail{}, err
		}
		row.AmountCNY = domain.FormatCNYCents(cents)
		row.Percentage = domain.FormatPercentRatio(cents, totalCents)
		catBreakdown = append(catBreakdown, row)
	}
	if err := catRows.Err(); err != nil {
		return domain.TripDetail{}, err
	}

	// Account breakdown
	accRows, err := s.queryContext(
		ctx,
		`SELECT
  a.id,
  a.name,
  COALESCE(SUM(e.amount_cny), 0)::numeric(14, 2)::text,
  COUNT(1)
FROM trip_expenses e
JOIN accounts a ON a.id = e.account_id
WHERE e.trip_id = ?
GROUP BY a.id, a.name, a.sort_order
ORDER BY SUM(e.amount_cny) DESC, a.sort_order ASC, a.id ASC`,
		tripID,
	)
	if err != nil {
		return domain.TripDetail{}, err
	}
	defer accRows.Close()

	accBreakdown := make([]domain.TripAccountBreakdown, 0, 8)
	accIdx := make(map[int64]int)
	for accRows.Next() {
		var (
			row     domain.TripAccountBreakdown
			amtText string
		)
		if err := accRows.Scan(&row.AccountID, &row.AccountName, &amtText, &row.Count); err != nil {
			return domain.TripDetail{}, err
		}
		cents, err := domain.ParseCNYCents(amtText)
		if err != nil {
			return domain.TripDetail{}, err
		}
		row.TotalCNY = domain.FormatCNYCents(cents)
		row.ForeignTotals = []domain.CurrencyTotal{}
		accIdx[row.AccountID] = len(accBreakdown)
		accBreakdown = append(accBreakdown, row)
	}
	if err := accRows.Err(); err != nil {
		return domain.TripDetail{}, err
	}

	// Per-account foreign currency totals
	afRows, err := s.queryContext(
		ctx,
		`SELECT account_id, UPPER(foreign_currency) AS cur, SUM(foreign_amount)::numeric(14, 4)::text
FROM trip_expenses
WHERE trip_id = ? AND foreign_currency IS NOT NULL AND foreign_amount IS NOT NULL
GROUP BY account_id, UPPER(foreign_currency)
ORDER BY account_id ASC, cur ASC`,
		tripID,
	)
	if err != nil {
		return domain.TripDetail{}, err
	}
	defer afRows.Close()

	for afRows.Next() {
		var (
			accID   int64
			cur     string
			amtText string
		)
		if err := afRows.Scan(&accID, &cur, &amtText); err != nil {
			return domain.TripDetail{}, err
		}
		idx, ok := accIdx[accID]
		if !ok {
			continue
		}
		amt := amtText
		if units, err := domain.ParseForeignUnits(amtText); err == nil {
			amt = domain.FormatForeignUnits(units)
		}
		accBreakdown[idx].ForeignTotals = append(accBreakdown[idx].ForeignTotals, domain.CurrencyTotal{
			Currency: cur,
			Amount:   amt,
		})
	}
	if err := afRows.Err(); err != nil {
		return domain.TripDetail{}, err
	}

	expenses, err := s.ListTripExpenses(ctx, tripID, expenseOrder)
	if err != nil {
		return domain.TripDetail{}, err
	}

	var settlementTx *domain.Transaction
	if summary.SettlementTransactionID != nil {
		tx, err := s.GetTransactionByID(ctx, *summary.SettlementTransactionID)
		if err == nil {
			settlementTx = &tx
		}
	}

	return domain.TripDetail{
		Trip:                  summary,
		CategoryBreakdown:     catBreakdown,
		AccountBreakdown:      accBreakdown,
		Expenses:              expenses,
		SettlementTransaction: settlementTx,
	}, nil
}

func (s *Store) FindTripByName(ctx context.Context, name string) (domain.TripSummary, bool, error) {
	var id int64
	err := s.queryRowContext(
		ctx,
		`SELECT id FROM trips WHERE LOWER(name) = LOWER(?) LIMIT 1`,
		name,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TripSummary{}, false, nil
		}
		return domain.TripSummary{}, false, err
	}
	summary, err := s.GetTripSummary(ctx, id)
	if err != nil {
		return domain.TripSummary{}, false, err
	}
	return summary, true, nil
}

func (s *Store) FindActiveOngoingTrip(ctx context.Context) (domain.TripSummary, bool, error) {
	var id int64
	err := s.queryRowContext(
		ctx,
		`SELECT tr.id
FROM trips tr
LEFT JOIN (
  SELECT trip_id, MAX(occurred_at) AS last_expense_at
  FROM trip_expenses
  GROUP BY trip_id
) agg ON agg.trip_id = tr.id
WHERE tr.status = 'ongoing'
ORDER BY COALESCE(agg.last_expense_at, tr.created_at) DESC, tr.id DESC
LIMIT 1`,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TripSummary{}, false, nil
		}
		return domain.TripSummary{}, false, err
	}
	summary, err := s.GetTripSummary(ctx, id)
	if err != nil {
		return domain.TripSummary{}, false, err
	}
	return summary, true, nil
}

func (s *Store) CreateTrip(ctx context.Context, name string, note string) (domain.TripSummary, error) {
	if active, found, err := s.FindActiveOngoingTrip(ctx); err != nil {
		return domain.TripSummary{}, err
	} else if found {
		return domain.TripSummary{}, fmt.Errorf("%w: 当前已有进行中的旅行「%s」，同时只能有一个激活中的旅行，请先结账后再新建", domain.ErrConflict, active.Name)
	}

	var id int64
	err := s.queryRowContext(
		ctx,
		`INSERT INTO trips (name, status, note) VALUES (?, 'ongoing', ?) RETURNING id`,
		name,
		note,
	).Scan(&id)
	if err != nil {
		if isPGUniqueConstraint(err, "uq_trips_single_ongoing") {
			return domain.TripSummary{}, fmt.Errorf("%w: 当前已有进行中的旅行，同时只能有一个激活中的旅行，请先结账后再新建", domain.ErrConflict)
		}
		return domain.TripSummary{}, mapPGError(err, "trip name already exists")
	}
	return s.GetTripSummary(ctx, id)
}

func (s *Store) UpdateTrip(ctx context.Context, tripID int64, name string, note string) (domain.TripSummary, error) {
	res, err := s.execContext(
		ctx,
		`UPDATE trips SET name = ?, note = ? WHERE id = ?`,
		name,
		note,
		tripID,
	)
	if err != nil {
		return domain.TripSummary{}, mapPGError(err, "trip name already exists")
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return domain.TripSummary{}, err
	}
	if affected == 0 {
		return domain.TripSummary{}, fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
	}
	return s.GetTripSummary(ctx, tripID)
}

func (s *Store) DeleteTrip(ctx context.Context, tripID int64, force bool) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var (
			status         string
			settlementTxID sql.NullInt64
		)
		if err := tx.QueryRowContext(
			ctx,
			`SELECT status, settlement_transaction_id FROM trips WHERE id = $1 FOR UPDATE`,
			tripID,
		).Scan(&status, &settlementTxID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
			}
			return err
		}

		if status == string(domain.TripStatusSettled) {
			if !force {
				return fmt.Errorf("%w: 该旅行已结账入主账，请先撤销结账或传入 force=true 确认删除", domain.ErrConflict)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE trips SET settlement_transaction_id = NULL WHERE id = $1`, tripID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE trip_id = $1 AND source_type = 'trip_settlement'`, tripID); err != nil {
				return err
			}
		}

		_, err := tx.ExecContext(ctx, `DELETE FROM trips WHERE id = $1`, tripID)
		return err
	})
}

func (s *Store) ListTripExpenses(ctx context.Context, tripID int64, order string) ([]domain.TripExpense, error) {
	orderClause := "ORDER BY e.occurred_at DESC, e.id DESC"
	if strings.EqualFold(strings.TrimSpace(order), "asc") {
		orderClause = "ORDER BY e.occurred_at ASC, e.id ASC"
	}

	rows, err := s.queryContext(ctx, tripExpenseSelectColumns+` WHERE e.trip_id = ? `+orderClause, tripID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TripExpense, 0, 32)
	for rows.Next() {
		item, err := scanTripExpense(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetTripExpenseByID(ctx context.Context, tripID int64, expenseID int64) (domain.TripExpense, error) {
	item, err := scanTripExpense(s.queryRowContext(
		ctx,
		tripExpenseSelectColumns+` WHERE e.trip_id = ? AND e.id = ?`,
		tripID,
		expenseID,
	))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TripExpense{}, fmt.Errorf("%w: trip expense %d not found", domain.ErrNotFound, expenseID)
		}
		return domain.TripExpense{}, err
	}
	return item, nil
}

func (s *Store) GetTripExpenseByIdempotencyKey(ctx context.Context, key string) (domain.TripExpense, bool, error) {
	item, err := scanTripExpense(s.queryRowContext(
		ctx,
		tripExpenseSelectColumns+` WHERE e.idempotency_key = ?`,
		key,
	))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TripExpense{}, false, nil
		}
		return domain.TripExpense{}, false, err
	}
	return item, true, nil
}

type CreateTripExpenseInput struct {
	TripID          int64
	OccurredAt      time.Time
	CategoryID      int64
	AmountCNY       string
	AccountID       int64
	Note            string
	ForeignAmount   *string
	ForeignCurrency *string
	IdempotencyKey  *string
}

func insertTripExpense(ctx context.Context, q rowQuerier, in CreateTripExpenseInput) (int64, error) {
	var id int64
	err := q.QueryRowContext(
		ctx,
		rebind(`INSERT INTO trip_expenses (
  trip_id, occurred_at, category_id, amount_cny, account_id,
  note, foreign_amount, foreign_currency, idempotency_key
)
VALUES (?, ?, ?, ?::numeric(12, 2), ?, ?, ?::numeric(12, 4), ?, ?)
RETURNING id`),
		in.TripID,
		in.OccurredAt,
		in.CategoryID,
		in.AmountCNY,
		in.AccountID,
		in.Note,
		nullableString(in.ForeignAmount),
		nullableString(in.ForeignCurrency),
		nullableString(in.IdempotencyKey),
	).Scan(&id)
	return id, err
}

func (s *Store) CreateTripExpense(ctx context.Context, in CreateTripExpenseInput) (domain.TripExpense, bool, error) {
	if in.IdempotencyKey != nil && *in.IdempotencyKey != "" {
		if existing, found, err := s.GetTripExpenseByIdempotencyKey(ctx, *in.IdempotencyKey); err != nil {
			return domain.TripExpense{}, false, err
		} else if found {
			return existing, true, nil
		}
	}

	id, err := insertTripExpense(ctx, s.db, in)
	if err != nil {
		if in.IdempotencyKey != nil && *in.IdempotencyKey != "" {
			if existing, found, lookupErr := s.GetTripExpenseByIdempotencyKey(ctx, *in.IdempotencyKey); lookupErr == nil && found {
				return existing, true, nil
			}
		}
		return domain.TripExpense{}, false, mapPGError(err, "invalid trip expense parameters")
	}

	created, err := s.GetTripExpenseByID(ctx, in.TripID, id)
	return created, false, err
}

type UpdateTripExpenseInput struct {
	OccurredAt      time.Time
	CategoryID      int64
	AmountCNY       string
	AccountID       int64
	Note            string
	ForeignAmount   *string
	ForeignCurrency *string
}

func (s *Store) UpdateTripExpense(ctx context.Context, tripID int64, expenseID int64, in UpdateTripExpenseInput) (domain.TripExpense, error) {
	res, err := s.execContext(
		ctx,
		`UPDATE trip_expenses
SET occurred_at = ?,
    category_id = ?,
    amount_cny = ?::numeric(12, 2),
    account_id = ?,
    note = ?,
    foreign_amount = ?::numeric(12, 4),
    foreign_currency = ?,
    updated_at = NOW()
WHERE trip_id = ? AND id = ?`,
		in.OccurredAt,
		in.CategoryID,
		in.AmountCNY,
		in.AccountID,
		in.Note,
		nullableString(in.ForeignAmount),
		nullableString(in.ForeignCurrency),
		tripID,
		expenseID,
	)
	if err != nil {
		return domain.TripExpense{}, mapPGError(err, "invalid trip expense update")
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return domain.TripExpense{}, err
	}
	if affected == 0 {
		return domain.TripExpense{}, fmt.Errorf("%w: trip expense %d not found", domain.ErrNotFound, expenseID)
	}
	return s.GetTripExpenseByID(ctx, tripID, expenseID)
}

func (s *Store) DeleteTripExpense(ctx context.Context, tripID int64, expenseID int64) error {
	res, err := s.execContext(ctx, `DELETE FROM trip_expenses WHERE trip_id = ? AND id = ?`, tripID, expenseID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: trip expense %d not found", domain.ErrNotFound, expenseID)
	}
	return nil
}

type SettleTripInput struct {
	SplitReimbursementCents *int64
	SplitNote               *string
	OccurredAt              *time.Time
	CategoryID              *int64
	Note                    *string
	Now                     time.Time
}

// SettleTrip atomically settles an ongoing trip into transactions, or resyncs
// an already-settled trip's main ledger summary transaction.
func (s *Store) SettleTrip(ctx context.Context, tripID int64, in SettleTripInput) (domain.TripDetail, error) {
	if err := s.withTx(ctx, func(tx *sql.Tx) error {
		var (
			tripName       string
			status         string
			existingSplit  string
			existingNote   string
			settlementTxID sql.NullInt64
		)
		if err := tx.QueryRowContext(
			ctx,
			`SELECT name, status, split_reimbursement_cny::numeric(12, 2)::text, split_note, settlement_transaction_id
FROM trips
WHERE id = $1
FOR UPDATE`,
			tripID,
		).Scan(&tripName, &status, &existingSplit, &existingNote, &settlementTxID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
			}
			return err
		}

		var (
			totalText     string
			lastExpenseAt sql.NullTime
		)
		if err := tx.QueryRowContext(
			ctx,
			`SELECT COALESCE(SUM(amount_cny), 0)::numeric(14, 2)::text, MAX(occurred_at)
FROM trip_expenses
WHERE trip_id = $1`,
			tripID,
		).Scan(&totalText, &lastExpenseAt); err != nil {
			return err
		}

		totalCents, err := domain.ParseCNYCents(totalText)
		if err != nil {
			return err
		}

		splitCents, err := domain.ParseCNYCents(existingSplit)
		if err != nil {
			return err
		}
		if in.SplitReimbursementCents != nil {
			splitCents = *in.SplitReimbursementCents
		}
		if splitCents < 0 {
			return fmt.Errorf("%w: 同行分摊返还金额不能为负数", domain.ErrBadRequest)
		}

		netCents := totalCents - splitCents
		if netCents < 0 {
			return fmt.Errorf("%w: 同行分摊返还金额（%s）不能超过旅行总花费（%s）",
				domain.ErrBadRequest, domain.FormatCNYCents(splitCents), domain.FormatCNYCents(totalCents))
		}

		splitNote := existingNote
		if in.SplitNote != nil {
			splitNote = *in.SplitNote
		}

		// Determine settlement category, occurred_at, and note.
		var existingTxCatID int64
		var existingTxTime time.Time
		var existingTxNote string
		hasExistingTx := false
		if settlementTxID.Valid {
			if err := tx.QueryRowContext(
				ctx,
				`SELECT category_id, occurred_at, note FROM transactions WHERE id = $1`,
				settlementTxID.Int64,
			).Scan(&existingTxCatID, &existingTxTime, &existingTxNote); err == nil {
				hasExistingTx = true
			}
		}

		var categoryID int64
		if in.CategoryID != nil && *in.CategoryID > 0 {
			categoryID = *in.CategoryID
		} else if hasExistingTx {
			categoryID = existingTxCatID
		} else {
			var defaultCat sql.NullInt64
			if err := tx.QueryRowContext(ctx, `SELECT default_trip_category_id FROM ledger_settings WHERE id = 1`).Scan(&defaultCat); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if defaultCat.Valid {
				categoryID = defaultCat.Int64
			} else {
				if err := tx.QueryRowContext(ctx, `SELECT id FROM categories WHERE direction = 'expense' ORDER BY sort_order ASC, id ASC LIMIT 1`).Scan(&categoryID); err != nil {
					return fmt.Errorf("%w: 未找到可用的支出分类", domain.ErrBadRequest)
				}
			}
		}

		// Ensure chosen category exists and is an expense category.
		var catDir string
		if err := tx.QueryRowContext(ctx, `SELECT direction FROM categories WHERE id = $1`, categoryID).Scan(&catDir); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: 入账分类不存在", domain.ErrBadRequest)
			}
			return err
		}
		if catDir != string(domain.DirectionExpense) {
			return fmt.Errorf("%w: 旅行结账入账分类必须为支出分类", domain.ErrBadRequest)
		}

		occurredAt := in.Now
		if in.OccurredAt != nil {
			occurredAt = *in.OccurredAt
		} else if hasExistingTx {
			occurredAt = existingTxTime
		} else if lastExpenseAt.Valid {
			occurredAt = lastExpenseAt.Time
		}

		txNote := tripName
		if in.Note != nil && *in.Note != "" {
			txNote = *in.Note
		} else if hasExistingTx && existingTxNote != "" {
			txNote = existingTxNote
		}

		splitStr := domain.FormatCNYCents(splitCents)
		netStr := domain.FormatCNYCents(netCents)

		if status == string(domain.TripStatusSettled) && settlementTxID.Valid && hasExistingTx {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE transactions
SET occurred_at = $1,
    category_id = $2,
    amount_cny = $3::numeric(12, 2),
    note = $4,
    updated_at = NOW()
WHERE id = $5 AND trip_id = $6 AND source_type = 'trip_settlement'`,
				occurredAt,
				categoryID,
				netStr,
				txNote,
				settlementTxID.Int64,
				tripID,
			); err != nil {
				return mapPGError(err, "update settlement transaction failed")
			}

			if _, err := tx.ExecContext(
				ctx,
				`UPDATE trips
SET status = 'settled',
    split_reimbursement_cny = $1::numeric(12, 2),
    split_note = $2,
    settlement_amount_cny = $3::numeric(12, 2),
    settled_at = NOW()
WHERE id = $4`,
				splitStr,
				splitNote,
				netStr,
				tripID,
			); err != nil {
				return err
			}
			return nil
		}

		var newTxID int64
		if err := tx.QueryRowContext(
			ctx,
			`INSERT INTO transactions (
  occurred_at, direction, category_id, amount_cny, account_id,
  source_type, trip_id, note
)
VALUES ($1, 'expense', $2, $3::numeric(12, 2), NULL, 'trip_settlement', $4, $5)
RETURNING id`,
			occurredAt,
			categoryID,
			netStr,
			tripID,
			txNote,
		).Scan(&newTxID); err != nil {
			return mapPGError(err, "trip already has a settlement transaction")
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE trips
SET status = 'settled',
    split_reimbursement_cny = $1::numeric(12, 2),
    split_note = $2,
    settlement_amount_cny = $3::numeric(12, 2),
    settlement_transaction_id = $4,
    settled_at = NOW()
WHERE id = $5`,
			splitStr,
			splitNote,
			netStr,
			newTxID,
			tripID,
		); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return domain.TripDetail{}, err
	}

	return s.GetTripDetail(ctx, tripID, "desc")
}

// UnsettleTrip atomically removes the main ledger settlement transaction and
// restores the trip to ongoing status.
func (s *Store) UnsettleTrip(ctx context.Context, tripID int64) (domain.TripDetail, error) {
	if err := s.withTx(ctx, func(tx *sql.Tx) error {
		var (
			status         string
			settlementTxID sql.NullInt64
		)
		if err := tx.QueryRowContext(
			ctx,
			`SELECT status, settlement_transaction_id FROM trips WHERE id = $1 FOR UPDATE`,
			tripID,
		).Scan(&status, &settlementTxID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
			}
			return err
		}
		if status != string(domain.TripStatusSettled) {
			return fmt.Errorf("%w: 该旅行尚未结账", domain.ErrConflict)
		}

		var activeTripName string
		if err := tx.QueryRowContext(
			ctx,
			`SELECT name FROM trips WHERE status = 'ongoing' AND id <> $1 LIMIT 1`,
			tripID,
		).Scan(&activeTripName); err == nil {
			return fmt.Errorf("%w: 当前已有进行中的旅行「%s」，同时只能有一个激活中的旅行，请先结账后再撤销本次结账", domain.ErrConflict, activeTripName)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE trips
SET status = 'ongoing',
    settlement_amount_cny = NULL,
    settlement_transaction_id = NULL,
    settled_at = NULL
WHERE id = $1`,
			tripID,
		); err != nil {
			if isPGUniqueConstraint(err, "uq_trips_single_ongoing") {
				return fmt.Errorf("%w: 当前已有进行中的旅行，同时只能有一个激活中的旅行，请先结账后再撤销本次结账", domain.ErrConflict)
			}
			return err
		}

		if settlementTxID.Valid {
			if _, err := tx.ExecContext(
				ctx,
				`DELETE FROM transactions WHERE id = $1 AND trip_id = $2 AND source_type = 'trip_settlement'`,
				settlementTxID.Int64,
				tripID,
			); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(
				ctx,
				`DELETE FROM transactions WHERE trip_id = $1 AND source_type = 'trip_settlement'`,
				tripID,
			); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return domain.TripDetail{}, err
	}

	return s.GetTripDetail(ctx, tripID, "desc")
}

func (s *Store) ListTripReconcile(ctx context.Context) ([]domain.TripReconcileRow, error) {
	rows, err := s.queryContext(
		ctx,
		`SELECT
  tr.id,
  tr.name,
  tr.status,
  COALESCE(agg.cnt, 0),
  COALESCE(agg.total_cny, 0)::numeric(14, 2)::text,
  tr.split_reimbursement_cny::numeric(12, 2)::text,
  tr.settlement_amount_cny::numeric(12, 2)::text
FROM trips tr
LEFT JOIN (
  SELECT trip_id, COUNT(1) AS cnt, COALESCE(SUM(amount_cny), 0) AS total_cny
  FROM trip_expenses
  GROUP BY trip_id
) agg ON agg.trip_id = tr.id
ORDER BY tr.id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TripReconcileRow, 0, 16)
	for rows.Next() {
		var (
			row         domain.TripReconcileRow
			totalText   string
			splitText   string
			settledText sql.NullString
		)
		if err := rows.Scan(&row.TripID, &row.Name, &row.Status, &row.ExpenseCount, &totalText, &splitText, &settledText); err != nil {
			return nil, err
		}
		if c, err := domain.ParseCNYCents(totalText); err == nil {
			row.TotalCNY = domain.FormatCNYCents(c)
		} else {
			row.TotalCNY = totalText
		}
		if c, err := domain.ParseCNYCents(splitText); err == nil {
			row.SplitReimbursementCNY = domain.FormatCNYCents(c)
		} else {
			row.SplitReimbursementCNY = splitText
		}
		if settledText.Valid {
			v := settledText.String
			if c, err := domain.ParseCNYCents(v); err == nil {
				v = domain.FormatCNYCents(c)
			}
			row.SettlementAmountCNY = &v
		}
		items = append(items, row)
	}
	return items, rows.Err()
}
