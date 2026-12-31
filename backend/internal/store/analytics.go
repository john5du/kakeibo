package store

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"kakeibo/backend/internal/domain"
)

func (s *Store) GetYearlyAnalytics(ctx context.Context, year int, loc *time.Location, now time.Time) (domain.YearlyAnalytics, error) {
	if loc == nil {
		loc = time.UTC
	}
	start := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	return readSnapshot(ctx, s, func(q querier) (domain.YearlyAnalytics, error) {
		settings, err := getSettingsQ(ctx, q, loc)
		if err != nil {
			return domain.YearlyAnalytics{}, err
		}
		years, err := listAvailableYears(ctx, q, loc.String(), now.In(loc).Year())
		if err != nil {
			return domain.YearlyAnalytics{}, err
		}
		report, err := aggregatePeriod(ctx, q, start, start.AddDate(1, 0, 0), "month", 12)
		if err != nil {
			return domain.YearlyAnalytics{}, err
		}
		months := make([]domain.MonthAggregate, len(report.calendar))
		for i, bucket := range report.calendar {
			months[i] = domain.MonthAggregate{
				Month: i + 1, Count: bucket.count,
				IncomeCNY:  domain.FormatCNYCents(bucket.income),
				ExpenseCNY: domain.FormatCNYCents(bucket.expense),
				BalanceCNY: domain.FormatCNYCents(bucket.income - bucket.expense),
			}
		}
		return domain.YearlyAnalytics{
			Year: year, Months: months, AvailableYears: years,
			BookName: settings.BookName, TrackingStartDate: settings.TrackingStartDate,
			TrackedDays:       computeTrackedDays(settings.TrackingStartDate, now.In(loc)),
			IncomeCNY:         domain.FormatCNYCents(report.income),
			ExpenseCNY:        domain.FormatCNYCents(report.expense),
			BalanceCNY:        domain.FormatCNYCents(report.income - report.expense),
			SavingsRate:       report.savingsRate(),
			TransactionCount:  report.count,
			ExpenseCategories: report.expenseCategories,
			IncomeCategories:  report.incomeCategories,
			ExpenseAccounts:   report.expenseAccounts,
		}, nil
	})
}

func (s *Store) GetMonthlyAnalytics(ctx context.Context, year int, month int, loc *time.Location) (domain.MonthlyAnalytics, error) {
	if loc == nil {
		loc = time.UTC
	}
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc)
	// Count calendar days, not 24-hour intervals across DST changes.
	dayCount := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return readSnapshot(ctx, s, func(q querier) (domain.MonthlyAnalytics, error) {
		report, err := aggregatePeriod(ctx, q, start, start.AddDate(0, 1, 0), "day", dayCount)
		if err != nil {
			return domain.MonthlyAnalytics{}, err
		}
		days := make([]domain.DayAggregate, len(report.calendar))
		for i, bucket := range report.calendar {
			days[i] = domain.DayAggregate{
				Day: i + 1, Count: bucket.count,
				IncomeCNY:  domain.FormatCNYCents(bucket.income),
				ExpenseCNY: domain.FormatCNYCents(bucket.expense),
			}
		}
		return domain.MonthlyAnalytics{
			Year: year, Month: month, Days: days,
			IncomeCNY:         domain.FormatCNYCents(report.income),
			ExpenseCNY:        domain.FormatCNYCents(report.expense),
			BalanceCNY:        domain.FormatCNYCents(report.income - report.expense),
			SavingsRate:       report.savingsRate(),
			TransactionCount:  report.count,
			ExpenseCategories: report.expenseCategories,
			IncomeCategories:  report.incomeCategories,
			ExpenseAccounts:   report.expenseAccounts,
		}, nil
	})
}

type ledgerTotals struct {
	income, expense int64 // exact cents
	count           int
}

// Ledger amounts are non-negative. A sum across otherwise valid buckets
// must fail explicitly if it cannot be represented in integer cents.
func (totals *ledgerTotals) add(group ledgerTotals) error {
	if group.income > math.MaxInt64-totals.income || group.expense > math.MaxInt64-totals.expense {
		return fmt.Errorf("ledger total exceeds int64 cents")
	}
	totals.income += group.income
	totals.expense += group.expense
	totals.count += group.count
	return nil
}

func (totals ledgerTotals) savingsRate() *string {
	if totals.income <= 0 {
		return nil
	}
	rate := domain.FormatPercentRatio(totals.income-totals.expense, totals.income)
	return &rate
}

type periodReport struct {
	ledgerTotals
	calendar          []ledgerTotals
	expenseCategories []domain.CategoryAggregate
	incomeCategories  []domain.CategoryAggregate
	expenseAccounts   []domain.AccountAggregate
}

// SUM(numeric) can exceed the precision of one payment. Convert to integer
// cents only after summing, without narrowing back to the column precision.
const ledgerTotalsSQL = `
  (COALESCE(SUM(amount_cny) FILTER (WHERE direction = 'income'), 0) * 100)::bigint,
  (COALESCE(SUM(amount_cny) FILTER (WHERE direction = 'expense'), 0) * 100)::bigint,
  COUNT(*)`

func aggregatePeriod(ctx context.Context, q querier, start, end time.Time, unit string, size int) (periodReport, error) {
	var report periodReport
	rows, err := queryRows(ctx, q, `SELECT
  date_part(?, occurred_at AT TIME ZONE ?)::int AS bucket,`+ledgerTotalsSQL+`
FROM transactions
WHERE occurred_at >= ? AND occurred_at < ?
GROUP BY bucket`, unit, start.Location().String(), start, end)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	report.calendar = make([]ledgerTotals, size)
	for rows.Next() {
		var index int
		var bucket ledgerTotals
		if err := rows.Scan(&index, &bucket.income, &bucket.expense, &bucket.count); err != nil {
			return report, err
		}
		if index < 1 || index > size {
			return report, fmt.Errorf("unexpected %s %d in ledger period starting %s", unit, index, start)
		}
		report.calendar[index-1] = bucket
		if err := report.add(bucket); err != nil {
			return report, err
		}
	}
	if err := rows.Err(); err != nil {
		return report, err
	}
	if err := report.loadCategories(ctx, q, start, end); err != nil {
		return report, err
	}
	report.expenseAccounts, err = aggregateExpenseAccounts(ctx, q, start, end, report.expense)
	return report, err
}

func (r *periodReport) loadCategories(ctx context.Context, q querier, start, end time.Time) error {
	rows, err := queryRows(ctx, q, `SELECT
  c.direction, c.id, c.name, c.emoji, c.color, c.is_active, c.sort_order,
  (COALESCE(SUM(t.amount_cny), 0) * 100)::bigint, COUNT(t.id)
FROM categories c
LEFT JOIN transactions t
  ON t.category_id = c.id AND t.direction = c.direction
  AND t.occurred_at >= ? AND t.occurred_at < ?
GROUP BY c.id
HAVING c.is_active OR COUNT(t.id) > 0
ORDER BY c.sort_order, c.id`, start, end)
	if err != nil {
		return err
	}
	defer rows.Close()

	r.expenseCategories = make([]domain.CategoryAggregate, 0, 12)
	r.incomeCategories = make([]domain.CategoryAggregate, 0, 6)
	for rows.Next() {
		var direction domain.Direction
		var item domain.CategoryAggregate
		var cents int64
		if err := rows.Scan(&direction, &item.CategoryID, &item.Name, &item.Emoji, &item.Color,
			&item.IsActive, &item.SortOrder, &cents, &item.Count); err != nil {
			return err
		}
		item.AmountCNY = domain.FormatCNYCents(cents)
		if direction == domain.DirectionIncome {
			item.Percentage = domain.FormatPercentRatio(cents, r.income)
			r.incomeCategories = append(r.incomeCategories, item)
		} else {
			item.Percentage = domain.FormatPercentRatio(cents, r.expense)
			r.expenseCategories = append(r.expenseCategories, item)
		}
	}
	return rows.Err()
}

func aggregateExpenseAccounts(ctx context.Context, q querier, start, end time.Time, total int64) ([]domain.AccountAggregate, error) {
	// Keep unused active accounts and the account-less settlement group in
	// the same scan. NULLS LAST places that group after the sorted accounts.
	rows, err := queryRows(ctx, q, `WITH spending AS (
  SELECT account_id, (SUM(amount_cny) * 100)::bigint AS cents, COUNT(*) AS tx_count,
         BOOL_AND(source_type = 'trip_settlement') AS all_settlements
  FROM transactions
  WHERE direction = 'expense' AND occurred_at >= ? AND occurred_at < ?
  GROUP BY account_id
)
SELECT a.id, COALESCE(a.name, ''), COALESCE(a.default_currency, 'CNY'),
       COALESCE(a.is_active, TRUE), COALESCE(a.sort_order, 0),
       COALESCE(s.cents, 0), COALESCE(s.tx_count, 0), COALESCE(s.all_settlements, FALSE)
FROM accounts a FULL JOIN spending s ON s.account_id = a.id
WHERE a.is_active OR s.tx_count > 0
ORDER BY a.sort_order NULLS LAST, a.id`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.AccountAggregate, 0, 8)
	for rows.Next() {
		var item domain.AccountAggregate
		var cents int64
		var allSettlements bool
		if err := rows.Scan(&item.AccountID, &item.Name, &item.DefaultCurrency,
			&item.IsActive, &item.SortOrder, &cents, &item.Count, &allSettlements); err != nil {
			return nil, err
		}
		if item.AccountID == nil {
			item.Name = "未指定账户"
			if allSettlements {
				item.Name = "旅行结账"
				item.IsTripSettlement = true
			}
			if len(items) > 0 {
				item.SortOrder = items[len(items)-1].SortOrder
			}
			item.SortOrder += 10
		}
		item.AmountCNY = domain.FormatCNYCents(cents)
		item.Percentage = domain.FormatPercentRatio(cents, total)
		items = append(items, item)
	}
	return items, rows.Err()
}

func listAvailableYears(ctx context.Context, q querier, tzName string, currentYear int) ([]int, error) {
	rows, err := queryRows(
		ctx, q,
		`SELECT DISTINCT EXTRACT(YEAR FROM occurred_at AT TIME ZONE ?)::int AS y
FROM transactions
ORDER BY y DESC`,
		tzName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	years := make([]int, 0, 4)
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, err
		}
		years = append(years, y)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !slices.Contains(years, currentYear) {
		years = append(years, currentYear)
		slices.SortFunc(years, func(a, b int) int { return b - a })
	}
	return years, nil
}

func listMonthlyReconcile(ctx context.Context, q querier, loc *time.Location) ([]domain.MonthlyReconcileRow, error) {
	rows, err := queryRows(ctx, q, `SELECT
  EXTRACT(YEAR FROM occurred_at AT TIME ZONE ?)::int AS y,
  EXTRACT(MONTH FROM occurred_at AT TIME ZONE ?)::int AS m,`+ledgerTotalsSQL+`
FROM transactions
GROUP BY y, m
ORDER BY y, m`, loc.String(), loc.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.MonthlyReconcileRow, 0, 16)
	for rows.Next() {
		var row domain.MonthlyReconcileRow
		var income, expense int64
		if err := rows.Scan(&row.Year, &row.Month, &income, &expense, &row.Count); err != nil {
			return nil, err
		}
		row.IncomeCNY = domain.FormatCNYCents(income)
		row.ExpenseCNY = domain.FormatCNYCents(expense)
		row.BalanceCNY = domain.FormatCNYCents(income - expense)
		items = append(items, row)
	}
	return items, rows.Err()
}

func computeTrackedDays(startDate *string, localNow time.Time) int {
	if startDate == nil || *startDate == "" {
		return 0
	}
	parsed, err := time.Parse("2006-01-02", *startDate)
	if err != nil {
		return 0
	}
	startDay := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.UTC)
	diff := int(today.Sub(startDay) / (24 * time.Hour))
	if diff < 0 {
		return 0
	}
	return diff
}
