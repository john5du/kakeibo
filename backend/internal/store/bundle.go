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

		// 1. Upsert categories from bundle
		for _, in := range req.Categories {
			dir, err := parseDirectionStrict(in.Direction)
			if err != nil {
				return err
			}
			name := domain.CleanText(in.Name)
			emoji := domain.CleanText(in.Emoji)
			if name == "" {
				continue
			}
			if _, ok := findCategoryInList(catList, dir, emoji+name); ok {
				continue
			}
			if _, ok := findCategoryInList(catList, dir, name); ok {
				continue
			}
			sortOrder := in.SortOrder
			if sortOrder <= 0 {
				sortOrder = nextCategorySortTx(catList, dir)
			}
			created, err := scanCategory(tx.QueryRowContext(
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
			catList = append(catList, created)
			result.CategoriesCreated++
		}

		// 2. Upsert accounts from bundle
		for _, in := range req.Accounts {
			name := domain.CleanText(in.Name)
			if name == "" {
				continue
			}
			if _, ok := findAccountInList(accList, name); ok {
				continue
			}
			cur := strings.ToUpper(domain.CleanText(in.DefaultCurrency))
			if cur == "" {
				cur = "CNY"
			}
			sortOrder := in.SortOrder
			if sortOrder <= 0 {
				sortOrder = nextAccountSortTx(accList)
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
			created, err := scanAccount(tx.QueryRowContext(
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
			accList = append(accList, created)
			result.AccountsCreated++
		}

		// Helper to resolve/ensure category or account referenced by rows.
		resolveOrCreateCategory := func(dir domain.Direction, raw string) (domain.Category, error) {
			cleaned := domain.CleanText(raw)
			if cleaned == "" {
				return domain.Category{}, fmt.Errorf("%w: missing category name", domain.ErrBadRequest)
			}
			if found, ok := findCategoryInList(catList, dir, cleaned); ok {
				return found, nil
			}
			emoji, plain := splitLeadingEmojiAndName(cleaned)
			if plain == "" {
				plain = cleaned
			}
			if found, ok := findCategoryInList(catList, dir, plain); ok {
				return found, nil
			}
			sortOrder := nextCategorySortTx(catList, dir)
			created, err := scanCategory(tx.QueryRowContext(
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
			catList = append(catList, created)
			result.CategoriesCreated++
			return created, nil
		}

		resolveOrCreateAccount := func(raw string, foreignCurrency string) (domain.Account, error) {
			cleaned := domain.CleanText(raw)
			if cleaned == "" {
				return domain.Account{}, fmt.Errorf("%w: missing account name", domain.ErrBadRequest)
			}
			if found, ok := findAccountInList(accList, cleaned); ok {
				return found, nil
			}
			defaultCur := "CNY"
			if fc := strings.ToUpper(domain.CleanText(foreignCurrency)); fc != "" {
				defaultCur = fc
			}
			sortOrder := nextAccountSortTx(accList)
			created, err := scanAccount(tx.QueryRowContext(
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
			accList = append(accList, created)
			result.AccountsCreated++
			return created, nil
		}

		// 3. Optional settings update
		if req.Settings != nil {
			var (
				bookName  string
				tripCatID *int64
			)
			if err := tx.QueryRowContext(
				ctx,
				`SELECT book_name, default_trip_category_id FROM ledger_settings WHERE id = 1`,
			).Scan(&bookName, &tripCatID); err != nil {
				return err
			}
			if bn := domain.CleanText(req.Settings.BookName); bn != "" {
				bookName = bn
			}
			if catName := domain.CleanText(req.Settings.DefaultTripCategoryName); catName != "" {
				cat, err := resolveOrCreateCategory(domain.DirectionExpense, catName)
				if err != nil {
					return err
				}
				tripCatID = &cat.ID
			}
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE ledger_settings
SET book_name = $1, default_trip_category_id = $2, updated_at = NOW()
WHERE id = 1`,
				bookName,
				tripCatID,
			); err != nil {
				return err
			}
		}

		// 4. Import normal transactions (idempotent via idempotency_key)
		for idx, item := range req.Transactions {
			dir, err := parseDirectionStrict(item.Direction)
			if err != nil {
				return fmt.Errorf("transactions[%d]: %w", idx, err)
			}
			occurredAt, err := domain.ParseOccurredAt(item.OccurredAt, loc, now)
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
			cat, err := resolveOrCreateCategory(dir, item.Category)
			if err != nil {
				return fmt.Errorf("transactions[%d]: %w", idx, err)
			}
			acc, err := resolveOrCreateAccount(item.Account, item.ForeignCurrency)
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

			res, err := tx.ExecContext(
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
				result.TransactionsSkipped++
			} else {
				result.TransactionsInserted++
			}
		}

		// 5. Import trips, trip expenses, and settlements
		for tIdx, tr := range req.Trips {
			tripName := domain.CleanText(tr.Name)
			if tripName == "" {
				return fmt.Errorf("trips[%d]: %w: trip name is required", tIdx, domain.ErrBadRequest)
			}

			var (
				tripID                     int64
				tripStatus                 string
				createdAsPendingSettlement bool
			)
			err := tx.QueryRowContext(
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
				if err := tx.QueryRowContext(
					ctx,
					`INSERT INTO trips (name, status, note) VALUES ($1, $2, $3) RETURNING id, status`,
					tripName,
					initialStatus,
					domain.CleanText(tr.Note),
				).Scan(&tripID, &tripStatus); err != nil {
					if isPGUniqueConstraint(err, "uq_trips_single_ongoing") {
						return fmt.Errorf("trips[%d]: %w: 同时只能有一个进行中的旅行，请先结账现有进行中的旅行", tIdx, domain.ErrConflict)
					}
					return fmt.Errorf("trips[%d]: %w", tIdx, err)
				}
				result.TripsCreated++
			} else if err != nil {
				return fmt.Errorf("trips[%d]: %w", tIdx, err)
			}

			for eIdx, exp := range tr.Expenses {
				occurredAt, err := domain.ParseOccurredAt(exp.OccurredAt, loc, now)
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
				cat, err := resolveOrCreateCategory(domain.DirectionExpense, exp.Category)
				if err != nil {
					return fmt.Errorf("trips[%d].expenses[%d]: %w", tIdx, eIdx, err)
				}
				acc, err := resolveOrCreateAccount(exp.Account, exp.ForeignCurrency)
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

				res, err := tx.ExecContext(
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
					result.TripExpensesSkipped++
				} else {
					result.TripExpensesInserted++
				}
			}

			// Settle trip if settlement info provided and trip is newly imported or still ongoing;
			// if already settled on a previous import and new expenses were backfilled,
			// recompute split_reimbursement_cny and split_note to stay consistent.
			if tr.Settlement != nil && tripStatus == string(domain.TripStatusSettled) && !createdAsPendingSettlement {
				var (
					totalText       string
					existingSettled sql.NullString
					existingNote    string
				)
				if err := tx.QueryRowContext(
					ctx,
					`SELECT
  COALESCE((SELECT SUM(amount_cny) FROM trip_expenses WHERE trip_id = t.id), 0)::numeric(14, 2)::text,
  t.settlement_amount_cny::numeric(12, 2)::text,
  t.split_note
FROM trips t
WHERE t.id = $1`,
					tripID,
				).Scan(&totalText, &existingSettled, &existingNote); err != nil {
					return err
				}
				totalCents, err := domain.ParseCNYCents(totalText)
				if err != nil {
					return err
				}
				if existingSettled.Valid {
					settledCents, err := domain.ParseCNYCents(existingSettled.String)
					if err != nil {
						return err
					}
					var splitCents int64
					if spRaw := tr.Settlement.SplitReimbursementCNY.String(); spRaw != "" {
						sp, err := domain.ParseCNYCents(spRaw)
						if err == nil && sp >= 0 {
							splitCents = sp
						}
					} else if totalCents >= settledCents {
						splitCents = totalCents - settledCents
					}
					splitNote := domain.CleanText(tr.Settlement.SplitNote)
					if splitNote == "" {
						splitNote = existingNote
					}
					if _, err := tx.ExecContext(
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
				}
			} else if tr.Settlement != nil {
				totalCents, lastExpenseAt, err := tripExpenseTotals(ctx, tx, tripID)
				if err != nil {
					return err
				}

				var splitCents, settlementCents int64
				settlementRaw := tr.Settlement.SettlementAmountCNY.String()
				if settlementRaw != "" {
					settlementCents, err = domain.ParseCNYCents(settlementRaw)
					if err != nil || settlementCents < 0 {
						return fmt.Errorf("trips[%d].settlement: %w: invalid settlementAmountCny %q", tIdx, domain.ErrBadRequest, settlementRaw)
					}
				}
				if splitRaw := tr.Settlement.SplitReimbursementCNY.String(); splitRaw != "" {
					splitCents, err = domain.ParseCNYCents(splitRaw)
					if err != nil || splitCents < 0 {
						return fmt.Errorf("trips[%d].settlement: %w: invalid splitReimbursementCny %q", tIdx, domain.ErrBadRequest, splitRaw)
					}
				} else if settlementRaw != "" {
					splitCents = max(0, totalCents-settlementCents)
				}
				if settlementRaw == "" {
					settlementCents = totalCents - splitCents
					if settlementCents < 0 {
						return fmt.Errorf("trips[%d].settlement: %w: split exceeds trip total", tIdx, domain.ErrBadRequest)
					}
				}

				occurredAt := now.In(loc)
				if domain.CleanText(tr.Settlement.OccurredAt) != "" {
					parsed, err := domain.ParseOccurredAt(tr.Settlement.OccurredAt, loc, now)
					if err != nil {
						return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
					}
					occurredAt = parsed
				} else if lastExpenseAt.Valid {
					occurredAt = lastExpenseAt.Time
				}

				var catID int64
				if catRaw := domain.CleanText(tr.Settlement.Category); catRaw != "" {
					cat, err := resolveOrCreateCategory(domain.DirectionExpense, catRaw)
					if err != nil {
						return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
					}
					catID = cat.ID
				} else {
					var defaultCat sql.NullInt64
					if err := tx.QueryRowContext(ctx, `SELECT default_trip_category_id FROM ledger_settings WHERE id = 1`).Scan(&defaultCat); err == nil && defaultCat.Valid {
						catID = defaultCat.Int64
					} else {
						cat, err := resolveOrCreateCategory(domain.DirectionExpense, "⛰️风景")
						if err != nil {
							return err
						}
						catID = cat.ID
					}
				}

				txNote := domain.CleanText(tr.Settlement.Note)
				if txNote == "" {
					txNote = tripName
				}

				var txID int64
				netStr := domain.FormatCNYCents(settlementCents)
				if err := tx.QueryRowContext(ctx, insertSettlementSQL,
					occurredAt, catID, netStr, tripID, txNote).Scan(&txID); err != nil {
					return fmt.Errorf("trips[%d].settlement: %w", tIdx, mapPGError(err, "trip settlement failed"))
				}
				if _, err := tx.ExecContext(ctx, markTripSettledSQL,
					domain.FormatCNYCents(splitCents), domain.CleanText(tr.Settlement.SplitNote),
					netStr, txID, occurredAt, tripID); err != nil {
					return fmt.Errorf("trips[%d].settlement: %w", tIdx, err)
				}
				result.TripsSettled++
			}
		}

		return nil
	}); err != nil {
		return domain.ImportBundleResult{}, err
	}

	monthly, err := s.ListMonthlyReconcile(ctx, loc)
	if err != nil {
		return domain.ImportBundleResult{}, err
	}
	trips, err := s.ListTripReconcile(ctx)
	if err != nil {
		return domain.ImportBundleResult{}, err
	}
	result.MonthlyReconcile = monthly
	result.TripReconcile = trips
	return result, nil
}

func (s *Store) ExportFullBackup(ctx context.Context, versionStr string, timezone string, loc *time.Location) (domain.FullBackupExport, error) {
	settings, err := s.GetSettings(ctx, loc)
	if err != nil {
		return domain.FullBackupExport{}, err
	}
	categories, err := s.ListCategories(ctx, "", true)
	if err != nil {
		return domain.FullBackupExport{}, err
	}
	accounts, err := s.ListAccounts(ctx, true)
	if err != nil {
		return domain.FullBackupExport{}, err
	}

	// Raw trips
	tripRows, err := s.queryContext(ctx, tripSelect+` ORDER BY tr.id ASC`)
	if err != nil {
		return domain.FullBackupExport{}, err
	}
	defer tripRows.Close()

	trips := make([]domain.Trip, 0, 16)
	for tripRows.Next() {
		tr, err := scanTrip(tripRows)
		if err != nil {
			return domain.FullBackupExport{}, err
		}
		trips = append(trips, tr)
	}
	if err := tripRows.Err(); err != nil {
		return domain.FullBackupExport{}, err
	}

	// All trip expenses
	expRows, err := s.queryContext(ctx, tripExpenseSelectColumns+` ORDER BY e.trip_id ASC, e.occurred_at ASC, e.id ASC`)
	if err != nil {
		return domain.FullBackupExport{}, err
	}
	defer expRows.Close()

	tripExpenses := make([]domain.TripExpense, 0, 64)
	for expRows.Next() {
		exp, err := scanTripExpense(expRows)
		if err != nil {
			return domain.FullBackupExport{}, err
		}
		tripExpenses = append(tripExpenses, exp)
	}
	if err := expRows.Err(); err != nil {
		return domain.FullBackupExport{}, err
	}

	// All transactions
	transactions, err := s.ListAllTransactionsForExport(ctx, domain.TransactionFilter{}, time.UTC)
	if err != nil {
		return domain.FullBackupExport{}, err
	}
	rules, err := s.ListRecurringRules(ctx, loc)
	if err != nil {
		return domain.FullBackupExport{}, err
	}
	offrampRaw, err := s.LoadOfframpRawData(ctx)
	if err != nil {
		return domain.FullBackupExport{}, err
	}

	return domain.FullBackupExport{
		ExportedAt:     time.Now().UTC(),
		Version:        versionStr,
		Timezone:       timezone,
		Settings:       settings,
		Categories:     categories,
		Accounts:       accounts,
		Trips:          trips,
		TripExpenses:   tripExpenses,
		Transactions:   transactions,
		RecurringRules: rules,
		Offramp:        offrampRaw,
	}, nil
}

func findCategoryInList(list []domain.Category, dir domain.Direction, raw string) (domain.Category, bool) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return domain.Category{}, false
	}
	// Exact match on emoji+name or name
	for _, c := range list {
		if c.Direction != dir {
			continue
		}
		if strings.EqualFold(c.Emoji+c.Name, cleaned) || strings.EqualFold(c.Name, cleaned) {
			return c, true
		}
	}
	// Normalized match (emoji & spaces stripped)
	key := domain.NormalizeCategoryKey(cleaned)
	if key == "" {
		return domain.Category{}, false
	}
	for _, c := range list {
		if c.Direction != dir {
			continue
		}
		if domain.NormalizeCategoryKey(c.Name) == key || domain.NormalizeCategoryKey(c.Emoji+c.Name) == key {
			return c, true
		}
	}
	return domain.Category{}, false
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

func parseDirectionStrict(raw string) (domain.Direction, error) {
	switch strings.ToLower(domain.CleanText(raw)) {
	case "", "expense", "支出":
		return domain.DirectionExpense, nil
	case "income", "收入":
		return domain.DirectionIncome, nil
	default:
		return "", fmt.Errorf("%w: invalid direction %q", domain.ErrBadRequest, raw)
	}
}

func parseOptionalForeign(amountRaw string, currencyRaw string) (any, any, error) {
	amtClean := domain.CleanText(amountRaw)
	curClean := strings.ToUpper(domain.CleanText(currencyRaw))
	if amtClean == "" {
		return nil, nil, nil
	}
	if curClean == "" {
		return nil, nil, fmt.Errorf("%w: foreignCurrency is required when foreignAmount is set", domain.ErrBadRequest)
	}
	units, err := domain.ParseForeignUnits(amtClean)
	if err != nil || units <= 0 {
		return nil, nil, fmt.Errorf("%w: invalid foreignAmount %q", domain.ErrBadRequest, amountRaw)
	}
	return domain.FormatForeignUnits(units), curClean, nil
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
