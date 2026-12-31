package store

import (
	"context"
	"slices"
	"time"

	"kakeibo/backend/internal/domain"
)

func (s *Store) GetYearlyAnalytics(ctx context.Context, year int, loc *time.Location, now time.Time) (domain.YearlyAnalytics, error) {
	if loc == nil {
		loc = time.UTC
	}
	tzName := loc.String()

	settings, err := s.GetSettings(ctx, loc)
	if err != nil {
		return domain.YearlyAnalytics{}, err
	}

	availableYears, err := s.listAvailableYears(ctx, tzName, now.In(loc).Year())
	if err != nil {
		return domain.YearlyAnalytics{}, err
	}

	yearStart := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	yearEnd := yearStart.AddDate(1, 0, 0)

	// 1–12 month rollup in configured timezone.
	months := make([]domain.MonthAggregate, 12)
	for i := 0; i < 12; i++ {
		months[i] = domain.MonthAggregate{
			Month:      i + 1,
			IncomeCNY:  "0.00",
			ExpenseCNY: "0.00",
			BalanceCNY: "0.00",
			Count:      0,
		}
	}

	rows, err := s.queryContext(
		ctx,
		`SELECT
  EXTRACT(MONTH FROM occurred_at AT TIME ZONE ?)::int AS m,
  COALESCE(SUM(CASE WHEN direction = 'income' THEN amount_cny ELSE 0 END), 0)::numeric(14, 2)::text,
  COALESCE(SUM(CASE WHEN direction = 'expense' THEN amount_cny ELSE 0 END), 0)::numeric(14, 2)::text,
  COUNT(1)
FROM transactions
WHERE occurred_at >= ? AND occurred_at < ?
GROUP BY m
ORDER BY m ASC`,
		tzName,
		yearStart,
		yearEnd,
	)
	if err != nil {
		return domain.YearlyAnalytics{}, err
	}
	defer rows.Close()

	var (
		totalIncomeCents  int64
		totalExpenseCents int64
		totalCount        int
	)
	for rows.Next() {
		var (
			monthNum    int
			incomeText  string
			expenseText string
			cnt         int
		)
		if err := rows.Scan(&monthNum, &incomeText, &expenseText, &cnt); err != nil {
			return domain.YearlyAnalytics{}, err
		}
		if monthNum < 1 || monthNum > 12 {
			continue
		}
		incCents, err := domain.ParseCNYCents(incomeText)
		if err != nil {
			return domain.YearlyAnalytics{}, err
		}
		expCents, err := domain.ParseCNYCents(expenseText)
		if err != nil {
			return domain.YearlyAnalytics{}, err
		}
		totalIncomeCents += incCents
		totalExpenseCents += expCents
		totalCount += cnt

		months[monthNum-1] = domain.MonthAggregate{
			Month:      monthNum,
			IncomeCNY:  domain.FormatCNYCents(incCents),
			ExpenseCNY: domain.FormatCNYCents(expCents),
			BalanceCNY: domain.FormatCNYCents(incCents - expCents),
			Count:      cnt,
		}
	}
	if err := rows.Err(); err != nil {
		return domain.YearlyAnalytics{}, err
	}

	expenseCats, err := s.aggregateCategoriesInRange(ctx, domain.DirectionExpense, yearStart, yearEnd, totalExpenseCents)
	if err != nil {
		return domain.YearlyAnalytics{}, err
	}
	incomeCats, err := s.aggregateCategoriesInRange(ctx, domain.DirectionIncome, yearStart, yearEnd, totalIncomeCents)
	if err != nil {
		return domain.YearlyAnalytics{}, err
	}
	expenseAccounts, err := s.aggregateAccountsInRange(ctx, domain.DirectionExpense, yearStart, yearEnd, totalExpenseCents)
	if err != nil {
		return domain.YearlyAnalytics{}, err
	}

	balanceCents := totalIncomeCents - totalExpenseCents
	trackedDays := computeTrackedDays(settings.TrackingStartDate, now.In(loc))

	return domain.YearlyAnalytics{
		Year:              year,
		BookName:          settings.BookName,
		TrackingStartDate: settings.TrackingStartDate,
		TrackedDays:       trackedDays,
		AvailableYears:    availableYears,
		IncomeCNY:         domain.FormatCNYCents(totalIncomeCents),
		ExpenseCNY:        domain.FormatCNYCents(totalExpenseCents),
		BalanceCNY:        domain.FormatCNYCents(balanceCents),
		SavingsRate:       savingsRate(balanceCents, totalIncomeCents),
		TransactionCount:  totalCount,
		ExpenseCategories: expenseCats,
		IncomeCategories:  incomeCats,
		ExpenseAccounts:   expenseAccounts,
		Months:            months,
	}, nil
}

func savingsRate(balanceCents, incomeCents int64) *string {
	if incomeCents <= 0 {
		return nil
	}
	rate := domain.FormatPercentRatio(balanceCents, incomeCents)
	return &rate
}

func (s *Store) GetMonthlyAnalytics(ctx context.Context, year int, month int, loc *time.Location) (domain.MonthlyAnalytics, error) {
	if loc == nil {
		loc = time.UTC
	}
	monthStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc)
	monthEnd := monthStart.AddDate(0, 1, 0)

	// Derive both the calendar and its totals from the same scan. A local
	// calendar day can be shorter or longer than 24 hours across DST.
	dayCount := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	days := make([]domain.DayAggregate, dayCount)
	for i := range days {
		days[i] = domain.DayAggregate{Day: i + 1, IncomeCNY: "0.00", ExpenseCNY: "0.00"}
	}
	rows, err := s.queryContext(ctx, `SELECT
  EXTRACT(DAY FROM occurred_at AT TIME ZONE ?)::int AS d,
  (COALESCE(SUM(amount_cny) FILTER (WHERE direction = 'income'), 0) * 100)::bigint,
  (COALESCE(SUM(amount_cny) FILTER (WHERE direction = 'expense'), 0) * 100)::bigint,
  COUNT(*)
FROM transactions
WHERE occurred_at >= ? AND occurred_at < ?
GROUP BY d`, loc.String(), monthStart, monthEnd)
	if err != nil {
		return domain.MonthlyAnalytics{}, err
	}
	defer rows.Close()
	var incomeCents, expenseCents int64
	var totalCount int
	for rows.Next() {
		var day, count int
		var income, expense int64
		if err := rows.Scan(&day, &income, &expense, &count); err != nil {
			return domain.MonthlyAnalytics{}, err
		}
		days[day-1] = domain.DayAggregate{
			Day:        day,
			IncomeCNY:  domain.FormatCNYCents(income),
			ExpenseCNY: domain.FormatCNYCents(expense),
			Count:      count,
		}
		incomeCents += income
		expenseCents += expense
		totalCount += count
	}
	if err := rows.Err(); err != nil {
		return domain.MonthlyAnalytics{}, err
	}

	expenseCats, err := s.aggregateCategoriesInRange(ctx, domain.DirectionExpense, monthStart, monthEnd, expenseCents)
	if err != nil {
		return domain.MonthlyAnalytics{}, err
	}
	incomeCats, err := s.aggregateCategoriesInRange(ctx, domain.DirectionIncome, monthStart, monthEnd, incomeCents)
	if err != nil {
		return domain.MonthlyAnalytics{}, err
	}
	expenseAccounts, err := s.aggregateAccountsInRange(ctx, domain.DirectionExpense, monthStart, monthEnd, expenseCents)
	if err != nil {
		return domain.MonthlyAnalytics{}, err
	}

	return domain.MonthlyAnalytics{
		Days:              days,
		Year:              year,
		Month:             month,
		IncomeCNY:         domain.FormatCNYCents(incomeCents),
		ExpenseCNY:        domain.FormatCNYCents(expenseCents),
		BalanceCNY:        domain.FormatCNYCents(incomeCents - expenseCents),
		SavingsRate:       savingsRate(incomeCents-expenseCents, incomeCents),
		TransactionCount:  totalCount,
		ExpenseCategories: expenseCats,
		IncomeCategories:  incomeCats,
		ExpenseAccounts:   expenseAccounts,
	}, nil
}

func (s *Store) aggregateCategoriesInRange(
	ctx context.Context,
	direction domain.Direction,
	start time.Time,
	end time.Time,
	directionTotalCents int64,
) ([]domain.CategoryAggregate, error) {
	rows, err := s.queryContext(
		ctx,
		`SELECT
  c.id,
  c.name,
  c.emoji,
  c.color,
  c.is_active,
  c.sort_order,
  COALESCE(SUM(t.amount_cny), 0)::numeric(14, 2)::text AS total_amount,
  COUNT(t.id) AS tx_count
FROM categories c
LEFT JOIN transactions t
  ON t.category_id = c.id
  AND t.direction = c.direction
  AND t.occurred_at >= ?
  AND t.occurred_at < ?
WHERE c.direction = ?
GROUP BY c.id, c.name, c.emoji, c.color, c.is_active, c.sort_order
HAVING c.is_active = TRUE OR COUNT(t.id) > 0
ORDER BY c.sort_order ASC, c.id ASC`,
		start,
		end,
		string(direction),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.CategoryAggregate, 0, 12)
	for rows.Next() {
		var (
			item       domain.CategoryAggregate
			amountText string
		)
		if err := rows.Scan(
			&item.CategoryID,
			&item.Name,
			&item.Emoji,
			&item.Color,
			&item.IsActive,
			&item.SortOrder,
			&amountText,
			&item.Count,
		); err != nil {
			return nil, err
		}
		amtCents, err := domain.ParseCNYCents(amountText)
		if err != nil {
			return nil, err
		}
		item.AmountCNY = domain.FormatCNYCents(amtCents)
		item.Percentage = domain.FormatPercentRatio(amtCents, directionTotalCents)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) aggregateAccountsInRange(
	ctx context.Context,
	direction domain.Direction,
	start time.Time,
	end time.Time,
	directionTotalCents int64,
) ([]domain.AccountAggregate, error) {
	rows, err := s.queryContext(
		ctx,
		`SELECT
  a.id,
  a.name,
  a.default_currency,
  a.is_active,
  a.sort_order,
  COALESCE(SUM(t.amount_cny), 0)::numeric(14, 2)::text AS total_amount,
  COUNT(t.id) AS tx_count
FROM accounts a
LEFT JOIN transactions t
  ON t.account_id = a.id
  AND t.direction = ?
  AND t.occurred_at >= ?
  AND t.occurred_at < ?
GROUP BY a.id, a.name, a.default_currency, a.is_active, a.sort_order
HAVING a.is_active = TRUE OR COUNT(t.id) > 0
ORDER BY a.sort_order ASC, a.id ASC`,
		string(direction),
		start,
		end,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.AccountAggregate, 0, 8)
	maxSortOrder := 0
	for rows.Next() {
		var (
			accID      int64
			item       domain.AccountAggregate
			amountText string
		)
		if err := rows.Scan(
			&accID,
			&item.Name,
			&item.DefaultCurrency,
			&item.IsActive,
			&item.SortOrder,
			&amountText,
			&item.Count,
		); err != nil {
			return nil, err
		}
		amtCents, err := domain.ParseCNYCents(amountText)
		if err != nil {
			return nil, err
		}
		idCopy := accID
		item.AccountID = &idCopy
		item.AmountCNY = domain.FormatCNYCents(amtCents)
		item.Percentage = domain.FormatPercentRatio(amtCents, directionTotalCents)
		if len(items) == 0 || item.SortOrder > maxSortOrder {
			maxSortOrder = item.SortOrder
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var (
		nullAmountText    string
		nullCount         int
		allTripSettlement bool
	)
	if err := s.queryRowContext(
		ctx,
		`SELECT
  COALESCE(SUM(amount_cny), 0)::numeric(14, 2)::text,
  COUNT(1),
  COALESCE(BOOL_AND(source_type = 'trip_settlement'), FALSE)
FROM transactions
WHERE direction = ?
  AND account_id IS NULL
  AND occurred_at >= ?
  AND occurred_at < ?`,
		string(direction),
		start,
		end,
	).Scan(&nullAmountText, &nullCount, &allTripSettlement); err != nil {
		return nil, err
	}
	if nullCount > 0 {
		amtCents, err := domain.ParseCNYCents(nullAmountText)
		if err != nil {
			return nil, err
		}
		name := "未指定账户"
		if allTripSettlement {
			name = "旅行结账"
		}
		items = append(items, domain.AccountAggregate{
			AccountID:        nil,
			Name:             name,
			DefaultCurrency:  "CNY",
			IsActive:         true,
			SortOrder:        maxSortOrder + 10,
			AmountCNY:        domain.FormatCNYCents(amtCents),
			Percentage:       domain.FormatPercentRatio(amtCents, directionTotalCents),
			Count:            nullCount,
			IsTripSettlement: allTripSettlement,
		})
	}

	return items, nil
}

func (s *Store) listAvailableYears(ctx context.Context, tzName string, currentYear int) ([]int, error) {
	rows, err := s.queryContext(
		ctx,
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

func (s *Store) ListMonthlyReconcile(ctx context.Context, loc *time.Location) ([]domain.MonthlyReconcileRow, error) {
	if loc == nil {
		loc = time.UTC
	}
	tzName := loc.String()
	rows, err := s.queryContext(
		ctx,
		`SELECT
  EXTRACT(YEAR FROM occurred_at AT TIME ZONE ?)::int AS y,
  EXTRACT(MONTH FROM occurred_at AT TIME ZONE ?)::int AS m,
  COALESCE(SUM(CASE WHEN direction = 'income' THEN amount_cny ELSE 0 END), 0)::numeric(14, 2)::text,
  COALESCE(SUM(CASE WHEN direction = 'expense' THEN amount_cny ELSE 0 END), 0)::numeric(14, 2)::text,
  COUNT(1)
FROM transactions
GROUP BY y, m
ORDER BY y ASC, m ASC`,
		tzName,
		tzName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.MonthlyReconcileRow, 0, 16)
	for rows.Next() {
		var (
			row         domain.MonthlyReconcileRow
			incomeText  string
			expenseText string
		)
		if err := rows.Scan(&row.Year, &row.Month, &incomeText, &expenseText, &row.Count); err != nil {
			return nil, err
		}
		incCents, err := domain.ParseCNYCents(incomeText)
		if err != nil {
			return nil, err
		}
		expCents, err := domain.ParseCNYCents(expenseText)
		if err != nil {
			return nil, err
		}
		row.IncomeCNY = domain.FormatCNYCents(incCents)
		row.ExpenseCNY = domain.FormatCNYCents(expCents)
		row.BalanceCNY = domain.FormatCNYCents(incCents - expCents)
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
