package store

import (
	"context"
	"fmt"

	"kakeibo/backend/internal/domain"
)

func scanTripSummaryRow(scanner rowScanner) (domain.TripSummary, error) {
	var item domain.TripSummary
	trip, err := scanTrip(scanner, &item.FirstExpenseAt, &item.LastExpenseAt, &item.ExpenseCount, &item.TotalCNY)
	if err != nil {
		return domain.TripSummary{}, err
	}
	item.Trip = trip

	splitCents, err := domain.ParseCNYCents(item.SplitReimbursementCNY)
	if err != nil {
		return domain.TripSummary{}, err
	}
	totalCents, err := domain.ParseCNYTotalCents(item.TotalCNY)
	if err != nil {
		return domain.TripSummary{}, err
	}
	item.NetCNY = domain.FormatCNYCents(totalCents - splitCents)
	item.ForeignTotals = []domain.CurrencyTotal{}

	item.NeedsResync = item.Status == domain.TripStatusSettled &&
		(item.SettlementAmountCNY == nil || *item.SettlementAmountCNY != item.NetCNY)
	return item, nil
}

const tripSummaryBaseQuery = `
SELECT ` + tripColumns + `,
  agg.first_expense_at,
  agg.last_expense_at,
  COALESCE(agg.expense_count, 0),
  COALESCE(agg.total_cny, 0.00)::text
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
	return readSnapshot(ctx, s, func(q querier) ([]domain.TripSummary, error) {
		return tripSummaries(ctx, q, nil)
	})
}

func (s *Store) GetTripSummary(ctx context.Context, tripID int64) (domain.TripSummary, error) {
	return readSnapshot(ctx, s, func(q querier) (domain.TripSummary, error) {
		return getTripSummary(ctx, q, tripID)
	})
}

func getTripSummary(ctx context.Context, q querier, tripID int64) (domain.TripSummary, error) {
	items, err := tripSummaries(ctx, q, &tripID)
	if err != nil {
		return domain.TripSummary{}, err
	}
	if len(items) == 0 {
		return domain.TripSummary{}, fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
	}
	return items[0], nil
}

func tripSummaries(ctx context.Context, q querier, tripID *int64) ([]domain.TripSummary, error) {
	query := tripSummaryBaseQuery
	var args []any
	if tripID != nil {
		query += " WHERE tr.id = ?"
		args = append(args, *tripID)
	} else {
		query += `
ORDER BY (tr.status = 'ongoing') DESC, COALESCE(agg.last_expense_at, tr.created_at) DESC, tr.id DESC`
	}
	rows, err := queryRows(ctx, q, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TripSummary, 0)
	for rows.Next() {
		item, err := scanTripSummaryRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}

	totals, err := tripForeignTotals(ctx, q, tripID, false)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if currencies := totals[items[i].ID]; len(currencies) > 0 {
			items[i].ForeignTotals = currencies
		}
	}
	return items, nil
}

// The list and detail views use the same exact four-decimal totals, grouped
// by trip for the summary or by account for the breakdown of one trip.
func tripForeignTotals(ctx context.Context, q querier, tripID *int64, byAccount bool) (map[int64][]domain.CurrencyTotal, error) {
	group := "trip_id"
	if byAccount {
		group = "account_id"
	}
	query := `SELECT ` + group + `, UPPER(foreign_currency), (SUM(foreign_amount) * 10000)::bigint
FROM trip_expenses
WHERE foreign_currency IS NOT NULL AND foreign_amount IS NOT NULL`
	var args []any
	if tripID != nil {
		query += " AND trip_id = ?"
		args = append(args, *tripID)
	}
	rows, err := queryRows(ctx, q, query+" GROUP BY 1, 2 ORDER BY 1, 2", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	totals := make(map[int64][]domain.CurrencyTotal)
	for rows.Next() {
		var id, units int64
		var currency string
		if err := rows.Scan(&id, &currency, &units); err != nil {
			return nil, err
		}
		totals[id] = append(totals[id], domain.CurrencyTotal{
			Currency: currency, Amount: domain.FormatForeignUnits(units),
		})
	}
	return totals, rows.Err()
}

func (s *Store) GetTripDetail(ctx context.Context, tripID int64, expenseOrder string) (domain.TripDetail, error) {
	return readSnapshot(ctx, s, func(q querier) (domain.TripDetail, error) {
		return getTripDetail(ctx, q, tripID, expenseOrder)
	})
}

func getTripDetail(ctx context.Context, q querier, tripID int64, expenseOrder string) (domain.TripDetail, error) {
	summary, err := getTripSummary(ctx, q, tripID)
	if err != nil {
		return domain.TripDetail{}, err
	}
	totalCents, err := domain.ParseCNYTotalCents(summary.TotalCNY)
	if err != nil {
		return domain.TripDetail{}, err
	}

	// Category breakdown
	catRows, err := queryRows(
		ctx, q,
		`SELECT
  c.id,
  c.name,
  c.emoji,
  c.color,
  (SUM(e.amount_cny) * 100)::bigint,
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
			row   domain.TripCategoryBreakdown
			cents int64
		)
		if err := catRows.Scan(&row.CategoryID, &row.CategoryName, &row.CategoryEmoji, &row.CategoryColor, &cents, &row.Count); err != nil {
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
	accRows, err := queryRows(
		ctx, q,
		`SELECT
  a.id,
  a.name,
  (SUM(e.amount_cny) * 100)::bigint,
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
	for accRows.Next() {
		var (
			row   domain.TripAccountBreakdown
			cents int64
		)
		if err := accRows.Scan(&row.AccountID, &row.AccountName, &cents, &row.Count); err != nil {
			return domain.TripDetail{}, err
		}
		row.TotalCNY = domain.FormatCNYCents(cents)
		row.ForeignTotals = []domain.CurrencyTotal{}
		accBreakdown = append(accBreakdown, row)
	}
	if err := accRows.Err(); err != nil {
		return domain.TripDetail{}, err
	}

	totals, err := tripForeignTotals(ctx, q, &tripID, true)
	if err != nil {
		return domain.TripDetail{}, err
	}
	for i := range accBreakdown {
		if currencies := totals[accBreakdown[i].AccountID]; len(currencies) > 0 {
			accBreakdown[i].ForeignTotals = currencies
		}
	}

	expenses, err := listTripExpenses(ctx, q, tripID, expenseOrder)
	if err != nil {
		return domain.TripDetail{}, err
	}

	var settlementTx *domain.Transaction
	if summary.SettlementTransactionID != nil {
		tx, err := getTransactionByID(ctx, q, *summary.SettlementTransactionID)
		if err != nil {
			return domain.TripDetail{}, err
		}
		settlementTx = &tx
	}

	return domain.TripDetail{
		Trip:                  summary,
		CategoryBreakdown:     catBreakdown,
		AccountBreakdown:      accBreakdown,
		Expenses:              expenses,
		SettlementTransaction: settlementTx,
	}, nil
}

func listTripReconcile(ctx context.Context, q querier) ([]domain.TripReconcileRow, error) {
	rows, err := queryRows(
		ctx, q,
		`SELECT
  tr.id,
  tr.name,
  tr.status,
  COALESCE(agg.cnt, 0),
  COALESCE(agg.total_cny, 0.00)::text,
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
		var row domain.TripReconcileRow
		if err := rows.Scan(&row.TripID, &row.Name, &row.Status, &row.ExpenseCount,
			&row.TotalCNY, &row.SplitReimbursementCNY, &row.SettlementAmountCNY); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}
