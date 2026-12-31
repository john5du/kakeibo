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

type bundleImportSession struct {
	tx      *sql.Tx
	loc     *time.Location
	now     time.Time
	catList []domain.Category
	accList []domain.Account
	result  *domain.ImportBundleResult
}

// ImportBundle performs an atomic, idempotent bulk import of categories,
// accounts, settings, normal transactions, trips, trip expenses, and trip
// settlements inside a single PostgreSQL transaction.
func (s *Store) ImportBundle(ctx context.Context, req domain.ImportBundleRequest, loc *time.Location, now time.Time) (domain.ImportBundleResult, error) {
	if loc == nil {
		loc = time.UTC
	}

	var result domain.ImportBundleResult

	if err := s.withTx(ctx, func(tx *sql.Tx) error {
		// Include inactive categories and accounts when matching historical records.
		catList, err := listCategories(ctx, tx, "", true)
		if err != nil {
			return err
		}
		accList, err := listAccounts(ctx, tx, true)
		if err != nil {
			return err
		}

		sess := &bundleImportSession{
			tx:      tx,
			loc:     loc,
			now:     now,
			catList: catList,
			accList: accList,
			result:  &result,
		}

		if err := sess.importCategories(ctx, req.Categories); err != nil {
			return err
		}
		if err := sess.importAccounts(ctx, req.Accounts); err != nil {
			return err
		}
		if err := sess.importSettings(ctx, req.Settings); err != nil {
			return err
		}
		if err := sess.importTransactions(ctx, req.Transactions); err != nil {
			return err
		}
		if err := sess.importTrips(ctx, req.Trips); err != nil {
			return err
		}

		// Never report failure after committing the import. The reconciliation
		// must also include the entries written by this transaction.
		result.MonthlyReconcile, err = listMonthlyReconcile(ctx, tx, loc)
		if err != nil {
			return err
		}
		result.TripReconcile, err = listTripReconcile(ctx, tx)
		return err
	}); err != nil {
		return domain.ImportBundleResult{}, err
	}

	return result, nil
}

func (b *bundleImportSession) importCategories(ctx context.Context, items []domain.ImportCategoryInput) error {
	for _, in := range items {
		dir, err := domain.ParseDirection(in.Direction, true)
		if err != nil {
			return err
		}
		name := domain.CleanText(in.Name)
		emoji := domain.CleanText(in.Emoji)
		if name == "" {
			continue
		}
		if _, ok := domain.MatchCategory(b.catList, dir, emoji+name, false); ok {
			continue
		}
		if _, ok := domain.MatchCategory(b.catList, dir, name, false); ok {
			continue
		}
		sortOrder := in.SortOrder
		if sortOrder <= 0 {
			sortOrder = nextCategorySortTx(b.catList, dir)
		}
		created, err := scanCategory(b.tx.QueryRowContext(
			ctx,
			`INSERT INTO categories (direction, name, emoji, color, sort_order, is_active)
VALUES ($1, $2, $3, $4, $5, TRUE)
ON CONFLICT (direction, name) DO UPDATE SET name = EXCLUDED.name
RETURNING `+categoryColumns,
			string(dir),
			name,
			emoji,
			domain.CleanText(in.Color),
			sortOrder,
		))
		if err != nil {
			return err
		}
		b.catList = append(b.catList, created)
		b.result.CategoriesCreated++
	}
	return nil
}

func (b *bundleImportSession) importAccounts(ctx context.Context, items []domain.ImportAccountInput) error {
	for _, in := range items {
		name := domain.CleanText(in.Name)
		if name == "" {
			continue
		}
		if _, ok := findAccountInList(b.accList, name); ok {
			continue
		}
		cur := strings.ToUpper(domain.CleanText(in.DefaultCurrency))
		if cur == "" {
			cur = "CNY"
		}
		sortOrder := in.SortOrder
		if sortOrder <= 0 {
			sortOrder = nextAccountSortTx(b.accList)
		}
		rateScaled, err := domain.ParseFeeRateScaled(in.FeeRate.String())
		if err != nil {
			return fmt.Errorf("accounts[%s]: %w", name, err)
		}
		if in.FeeEnabled && rateScaled <= 0 {
			return fmt.Errorf("accounts[%s]: %w: 启用手续费时比例必须大于 0", name, domain.ErrBadRequest)
		}
		var thresholdCents int64
		if raw := in.FeeThresholdCNY.String(); raw != "" {
			thresholdCents, err = domain.ParseCNYCents(raw)
			if err != nil || thresholdCents < 0 {
				return fmt.Errorf("accounts[%s]: %w: 无效的手续费阈值 %q", name, domain.ErrBadRequest, raw)
			}
		}
		created, err := scanAccount(b.tx.QueryRowContext(
			ctx,
			`INSERT INTO accounts (name, default_currency, fee_enabled, fee_rate, fee_threshold_cny, sort_order, is_active)
VALUES ($1, $2, $3, $4::numeric(8, 6), $5::numeric(12, 2), $6, TRUE)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING `+accountColumns,
			name,
			cur,
			in.FeeEnabled,
			domain.FormatFeeRateScaled(rateScaled),
			domain.FormatCNYCents(thresholdCents),
			sortOrder,
		))
		if err != nil {
			return err
		}
		b.accList = append(b.accList, created)
		b.result.AccountsCreated++
	}
	return nil
}

func (b *bundleImportSession) resolveOrCreateCategory(ctx context.Context, dir domain.Direction, raw string) (domain.Category, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return domain.Category{}, fmt.Errorf("%w: missing category name", domain.ErrBadRequest)
	}
	if found, ok := domain.MatchCategory(b.catList, dir, cleaned, false); ok {
		return found, nil
	}
	emoji, plain := splitLeadingEmojiAndName(cleaned)
	if plain == "" {
		plain = cleaned
	}
	if found, ok := domain.MatchCategory(b.catList, dir, plain, false); ok {
		return found, nil
	}
	sortOrder := nextCategorySortTx(b.catList, dir)
	created, err := scanCategory(b.tx.QueryRowContext(
		ctx,
		`INSERT INTO categories (direction, name, emoji, color, sort_order, is_active)
VALUES ($1, $2, $3, '#7E8594', $4, TRUE)
RETURNING `+categoryColumns,
		string(dir),
		plain,
		emoji,
		sortOrder,
	))
	if err != nil {
		return domain.Category{}, err
	}
	b.catList = append(b.catList, created)
	b.result.CategoriesCreated++
	return created, nil
}

func (b *bundleImportSession) resolveOrCreateAccount(ctx context.Context, raw string, foreignCurrency string) (domain.Account, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return domain.Account{}, fmt.Errorf("%w: missing account name", domain.ErrBadRequest)
	}
	if found, ok := findAccountInList(b.accList, cleaned); ok {
		return found, nil
	}
	defaultCur := "CNY"
	if fc := strings.ToUpper(domain.CleanText(foreignCurrency)); fc != "" {
		defaultCur = fc
	}
	sortOrder := nextAccountSortTx(b.accList)
	created, err := scanAccount(b.tx.QueryRowContext(
		ctx,
		`INSERT INTO accounts (name, default_currency, sort_order, is_active)
VALUES ($1, $2, $3, TRUE)
RETURNING `+accountColumns,
		cleaned,
		defaultCur,
		sortOrder,
	))
	if err != nil {
		return domain.Account{}, err
	}
	b.accList = append(b.accList, created)
	b.result.AccountsCreated++
	return created, nil
}

func (b *bundleImportSession) importSettings(ctx context.Context, settings *domain.ImportSettingsInput) error {
	if settings == nil {
		return nil
	}
	var (
		bookName  string
		tripCatID *int64
	)
	if err := b.tx.QueryRowContext(
		ctx,
		`SELECT book_name, default_trip_category_id FROM ledger_settings WHERE id = 1`,
	).Scan(&bookName, &tripCatID); err != nil {
		return err
	}
	if bn := domain.CleanText(settings.BookName); bn != "" {
		bookName = bn
	}
	if catName := domain.CleanText(settings.DefaultTripCategoryName); catName != "" {
		cat, err := b.resolveOrCreateCategory(ctx, domain.DirectionExpense, catName)
		if err != nil {
			return err
		}
		tripCatID = &cat.ID
	}
	_, err := b.tx.ExecContext(
		ctx,
		`UPDATE ledger_settings
SET book_name = $1, default_trip_category_id = $2, updated_at = NOW()
WHERE id = 1`,
		bookName,
		tripCatID,
	)
	return err
}

func (b *bundleImportSession) importTransactions(ctx context.Context, items []domain.ImportTransactionInput) error {
	for idx, item := range items {
		dir, err := domain.ParseDirection(item.Direction, true)
		if err != nil {
			return fmt.Errorf("transactions[%d]: %w", idx, err)
		}
		occurredAt, err := domain.ParseOccurredAt(item.OccurredAt, b.loc, b.now)
		if err != nil {
			return fmt.Errorf("transactions[%d]: %w", idx, err)
		}
		amtCents, err := domain.ParseCNYCents(item.AmountCNY.String())
		if err != nil || amtCents <= 0 {
			return fmt.Errorf("transactions[%d]: %w: invalid amountCny %q", idx, domain.ErrBadRequest, item.AmountCNY.String())
		}
		feeStr, err := parseOptionalFee(item.FeeCNY.String(), dir, amtCents)
		if err != nil {
			return fmt.Errorf("transactions[%d]: %w", idx, err)
		}
		cat, err := b.resolveOrCreateCategory(ctx, dir, item.Category)
		if err != nil {
			return fmt.Errorf("transactions[%d]: %w", idx, err)
		}
		acc, err := b.resolveOrCreateAccount(ctx, item.Account, item.ForeignCurrency)
		if err != nil {
			return fmt.Errorf("transactions[%d]: %w", idx, err)
		}

		foreignAmtArg, foreignCurArg, err := parseOptionalForeign(item.ForeignAmount.String(), item.ForeignCurrency)
		if err != nil {
			return fmt.Errorf("transactions[%d]: %w", idx, err)
		}

		idempKey := domain.CleanText(item.IdempotencyKey)
		var idempArg any
		if idempKey != "" {
			idempArg = idempKey
		}

		res, err := b.tx.ExecContext(
			ctx,
			`INSERT INTO transactions (
  occurred_at, direction, category_id, amount_cny, fee_cny, account_id,
  source_type, trip_id, note, foreign_amount, foreign_currency, idempotency_key
)
VALUES ($1, $2, $3, $4::numeric(12, 2), $5::numeric(12, 2), $6, 'normal', NULL, $7, $8::numeric(12, 4), $9, $10)
ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING`,
			occurredAt,
			string(dir),
			cat.ID,
			domain.FormatCNYCents(amtCents),
			feeStr,
			acc.ID,
			domain.CleanText(item.Note),
			foreignAmtArg,
			foreignCurArg,
			idempArg,
		)
		if err != nil {
			return fmt.Errorf("transactions[%d]: %w", idx, mapPGError(err, "import transaction failed"))
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			b.result.TransactionsSkipped++
		} else {
			b.result.TransactionsInserted++
		}
	}
	return nil
}

func (b *bundleImportSession) importTrips(ctx context.Context, items []domain.ImportTripInput) error {
	for tIdx, tr := range items {
		tripName := domain.CleanText(tr.Name)
		if tripName == "" {
			return fmt.Errorf("trips[%d]: %w: trip name is required", tIdx, domain.ErrBadRequest)
		}

		tripID, tripStatus, createdAsPendingSettlement, err := b.upsertTripHeader(ctx, tIdx, tripName, tr)
		if err != nil {
			return err
		}

		if err := b.importTripExpenses(ctx, tIdx, tripID, tr.Expenses); err != nil {
			return err
		}

		// Settle trip if settlement info provided and trip is newly imported or still ongoing;
		// if already settled on a previous import and new expenses were backfilled,
		// recompute split_reimbursement_cny and split_note to stay consistent.
		if tr.Settlement != nil && tripStatus == string(domain.TripStatusSettled) && !createdAsPendingSettlement {
			if err := b.resyncSettledTrip(ctx, tIdx, tripID, tr.Settlement); err != nil {
				return err
			}
		} else if tr.Settlement != nil {
			if err := b.settleImportedTrip(ctx, tIdx, tripID, tripName, tr.Settlement); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *bundleImportSession) upsertTripHeader(ctx context.Context, tIdx int, tripName string, tr domain.ImportTripInput) (tripID int64, tripStatus string, createdAsPendingSettlement bool, err error) {
	err = b.tx.QueryRowContext(
		ctx,
		`SELECT id, status FROM trips WHERE name = $1 FOR UPDATE`,
		tripName,
	).Scan(&tripID, &tripStatus)
	if errors.Is(err, sql.ErrNoRows) {
		initialStatus := string(domain.TripStatusOngoing)
		if tr.Settlement != nil {
			// Insert already-settled historical trips as 'settled' so they do not
			// collide with the single-ongoing-trip partial unique index.
			initialStatus = string(domain.TripStatusSettled)
			createdAsPendingSettlement = true
		}
		if err := b.tx.QueryRowContext(
			ctx,
			`INSERT INTO trips (name, status, note) VALUES ($1, $2, $3) RETURNING id, status`,
			tripName,
			initialStatus,
			domain.CleanText(tr.Note),
		).Scan(&tripID, &tripStatus); err != nil {
			if isPGUniqueConstraint(err, "uq_trips_single_ongoing") {
				return 0, "", false, fmt.Errorf("trips[%d]: %w: 同时只能有一个进行中的旅行，请先结账现有进行中的旅行", tIdx, domain.ErrConflict)
			}
			return 0, "", false, fmt.Errorf("trips[%d]: %w", tIdx, err)
		}
		b.result.TripsCreated++
		return tripID, tripStatus, createdAsPendingSettlement, nil
	}
	if err != nil {
		return 0, "", false, fmt.Errorf("trips[%d]: %w", tIdx, err)
	}
	return tripID, tripStatus, false, nil
}

func (b *bundleImportSession) importTripExpenses(ctx context.Context, tIdx int, tripID int64, expenses []domain.ImportTripExpenseInput) error {
	for eIdx, exp := range expenses {
		occurredAt, err := domain.ParseOccurredAt(exp.OccurredAt, b.loc, b.now)
		if err != nil {
			return fmt.Errorf("trips[%d].expenses[%d]: %w", tIdx, eIdx, err)
		}
		amtCents, err := domain.ParseCNYCents(exp.AmountCNY.String())
		if err != nil || amtCents <= 0 {
			return fmt.Errorf("trips[%d].expenses[%d]: %w: invalid amountCny %q", tIdx, eIdx, domain.ErrBadRequest, exp.AmountCNY.String())
		}
		feeStr, err := parseOptionalFee(exp.FeeCNY.String(), domain.DirectionExpense, amtCents)
		if err != nil {
			return fmt.Errorf("trips[%d].expenses[%d]: %w", tIdx, eIdx, err)
		}
		cat, err := b.resolveOrCreateCategory(ctx, domain.DirectionExpense, exp.Category)
		if err != nil {
			return fmt.Errorf("trips[%d].expenses[%d]: %w", tIdx, eIdx, err)
		}
		acc, err := b.resolveOrCreateAccount(ctx, exp.Account, exp.ForeignCurrency)
		if err != nil {
			return fmt.Errorf("trips[%d].expenses[%d]: %w", tIdx, eIdx, err)
		}
		foreignAmtArg, foreignCurArg, err := parseOptionalForeign(exp.ForeignAmount.String(), exp.ForeignCurrency)
		if err != nil {
			return fmt.Errorf("trips[%d].expenses[%d]: %w", tIdx, eIdx, err)
		}
		idempKey := domain.CleanText(exp.IdempotencyKey)
		var idempArg any
		if idempKey != "" {
			idempArg = idempKey
		}

		res, err := b.tx.ExecContext(
			ctx,
			`INSERT INTO trip_expenses (
  trip_id, occurred_at, category_id, amount_cny, fee_cny, account_id,
  note, foreign_amount, foreign_currency, idempotency_key
)
VALUES ($1, $2, $3, $4::numeric(12, 2), $5::numeric(12, 2), $6, $7, $8::numeric(12, 4), $9, $10)
ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING`,
			tripID,
			occurredAt,
			cat.ID,
			domain.FormatCNYCents(amtCents),
			feeStr,
			acc.ID,
			domain.CleanText(exp.Note),
			foreignAmtArg,
			foreignCurArg,
			idempArg,
		)
		if err != nil {
			return fmt.Errorf("trips[%d].expenses[%d]: %w", tIdx, eIdx, mapPGError(err, "import trip expense failed"))
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			b.result.TripExpensesSkipped++
		} else {
			b.result.TripExpensesInserted++
		}
	}
	return nil
}

func (b *bundleImportSession) resyncSettledTrip(ctx context.Context, tIdx int, tripID int64, settlement *domain.ImportTripSettlementInput) error {
	var (
		totalCents      int64
		existingSettled sql.NullString
		existingNote    string
	)
	if err := b.tx.QueryRowContext(
		ctx,
		`SELECT
  COALESCE((SELECT SUM(amount_cny) * 100 FROM trip_expenses WHERE trip_id = t.id), 0)::bigint,
  t.settlement_amount_cny::numeric(12, 2)::text,
  t.split_note
FROM trips t
WHERE t.id = $1`,
		tripID,
	).Scan(&totalCents, &existingSettled, &existingNote); err != nil {
		return err
	}
	if !existingSettled.Valid {
		return nil
	}
	settledCents, err := domain.ParseCNYCents(existingSettled.String)
	if err != nil {
		return err
	}
	splitCents, err := importedSplitCents(settlement.SplitReimbursementCNY.String(), totalCents, settledCents)
	if err != nil {
		return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
	}
	splitNote := domain.CleanText(settlement.SplitNote)
	if splitNote == "" {
		splitNote = existingNote
	}
	if _, err := b.tx.ExecContext(
		ctx,
		`UPDATE trips
SET split_reimbursement_cny = $1::numeric(12, 2),
    split_note = $2
WHERE id = $3`,
		domain.FormatCNYCents(splitCents),
		splitNote,
		tripID,
	); err != nil {
		return fmt.Errorf("trips[%d].settlement resync: %w", tIdx, err)
	}
	return nil
}

// Apply the same validation when backfilling an imported trip as on the first
// import. A malformed split must never silently replace an existing one with zero.
func importedSplitCents(raw string, total, settled int64) (int64, error) {
	if raw != "" {
		cents, err := domain.ParseCNYCents(raw)
		if err != nil || cents < 0 {
			return 0, fmt.Errorf("%w: invalid splitReimbursementCny %q", domain.ErrBadRequest, raw)
		}
		return cents, nil
	}
	cents := max(0, total-settled)
	if cents > domain.MaxCNYCents {
		return 0, fmt.Errorf("%w: splitReimbursementCny exceeds the entry limit", domain.ErrBadRequest)
	}
	return cents, nil
}

func (b *bundleImportSession) settleImportedTrip(ctx context.Context, tIdx int, tripID int64, tripName string, settlement *domain.ImportTripSettlementInput) error {
	totalCents, lastExpenseAt, err := tripExpenseTotals(ctx, b.tx, tripID)
	if err != nil {
		return err
	}

	var splitCents, settlementCents int64
	settlementRaw := settlement.SettlementAmountCNY.String()
	if settlementRaw != "" {
		settlementCents, err = domain.ParseCNYCents(settlementRaw)
		if err != nil || settlementCents < 0 {
			return fmt.Errorf("trips[%d].settlement: %w: invalid settlementAmountCny %q", tIdx, domain.ErrBadRequest, settlementRaw)
		}
	}
	if splitRaw := settlement.SplitReimbursementCNY.String(); splitRaw != "" || settlementRaw != "" {
		splitCents, err = importedSplitCents(splitRaw, totalCents, settlementCents)
		if err != nil {
			return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
		}
	}
	if settlementRaw == "" {
		settlementCents = totalCents - splitCents
		if settlementCents < 0 || settlementCents > domain.MaxCNYCents {
			return fmt.Errorf("trips[%d].settlement: %w: settlementAmountCny out of range", tIdx, domain.ErrBadRequest)
		}
	}

	occurredAt := b.now.In(b.loc)
	if domain.CleanText(settlement.OccurredAt) != "" {
		parsed, err := domain.ParseOccurredAt(settlement.OccurredAt, b.loc, b.now)
		if err != nil {
			return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
		}
		occurredAt = parsed
	} else if lastExpenseAt.Valid {
		occurredAt = lastExpenseAt.Time
	}

	var catID int64
	if catRaw := domain.CleanText(settlement.Category); catRaw != "" {
		cat, err := b.resolveOrCreateCategory(ctx, domain.DirectionExpense, catRaw)
		if err != nil {
			return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
		}
		catID = cat.ID
	} else {
		var defaultCat sql.NullInt64
		if err := b.tx.QueryRowContext(ctx, `SELECT default_trip_category_id FROM ledger_settings WHERE id = 1`).Scan(&defaultCat); err == nil && defaultCat.Valid {
			catID = defaultCat.Int64
		} else {
			cat, err := b.resolveOrCreateCategory(ctx, domain.DirectionExpense, "⛰️风景")
			if err != nil {
				return err
			}
			catID = cat.ID
		}
	}

	txNote := domain.CleanText(settlement.Note)
	if txNote == "" {
		txNote = tripName
	}

	var txID int64
	netStr := domain.FormatCNYCents(settlementCents)
	if err := b.tx.QueryRowContext(ctx, insertSettlementSQL,
		occurredAt, catID, netStr, tripID, txNote).Scan(&txID); err != nil {
		return fmt.Errorf("trips[%d].settlement: %w", tIdx, mapPGError(err, "trip settlement failed"))
	}
	if _, err := b.tx.ExecContext(ctx, markTripSettledSQL,
		domain.FormatCNYCents(splitCents), domain.CleanText(settlement.SplitNote),
		netStr, txID, occurredAt, tripID); err != nil {
		return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
	}
	b.result.TripsSettled++
	return nil
}

func findAccountInList(list []domain.Account, raw string) (domain.Account, bool) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return domain.Account{}, false
	}
	for _, a := range list {
		if strings.EqualFold(a.Name, cleaned) {
			return a, true
		}
	}
	return domain.Account{}, false
}

func nextCategorySortTx(list []domain.Category, dir domain.Direction) int {
	maxOrder := 0
	for _, c := range list {
		if c.Direction == dir && c.SortOrder > maxOrder {
			maxOrder = c.SortOrder
		}
	}
	return maxOrder + 10
}

func nextAccountSortTx(list []domain.Account) int {
	maxOrder := 0
	for _, a := range list {
		if a.SortOrder > maxOrder {
			maxOrder = a.SortOrder
		}
	}
	return maxOrder + 10
}

func parseOptionalForeign(amountRaw string, currencyRaw string) (any, any, error) {
	amt, cur, err := domain.ParseOptionalForeign(amountRaw, currencyRaw, "")
	if err != nil {
		return nil, nil, err
	}
	if amt == nil {
		return nil, nil, nil
	}
	return *amt, *cur, nil
}

func parseOptionalFee(raw string, dir domain.Direction, amountCents int64) (string, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return "0.00", nil
	}
	feeCents, err := domain.ParseCNYCents(cleaned)
	if err != nil || feeCents < 0 {
		return "", fmt.Errorf("%w: invalid feeCny %q", domain.ErrBadRequest, raw)
	}
	if feeCents > 0 {
		if dir != domain.DirectionExpense {
			return "", fmt.Errorf("%w: income cannot have feeCny", domain.ErrBadRequest)
		}
		if feeCents >= amountCents {
			return "", fmt.Errorf("%w: feeCny must be less than amountCny", domain.ErrBadRequest)
		}
	}
	return domain.FormatCNYCents(feeCents), nil
}

func splitLeadingEmojiAndName(raw string) (emoji string, name string) {
	plain := domain.NormalizeCategoryKey(raw)
	if plain == "" {
		return "", raw
	}
	// Find where the plain text begins in raw to extract any leading emoji cluster.
	idx := strings.Index(strings.ToLower(raw), plain)
	if idx > 0 {
		return strings.TrimSpace(raw[:idx]), strings.TrimSpace(raw[idx:])
	}
	return "", strings.TrimSpace(raw)
}
