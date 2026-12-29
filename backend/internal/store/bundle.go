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
		// Load existing categories & accounts into lookup maps.
		catList, err := loadCategoriesTx(ctx, tx)
		if err != nil {
			return err
		}
		accList, err := loadAccountsTx(ctx, tx)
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
			var created domain.Category
			if err := tx.QueryRowContext(
				ctx,
				`INSERT INTO categories (direction, name, emoji, color, sort_order, is_active)
VALUES ($1, $2, $3, $4, $5, TRUE)
ON CONFLICT (direction, name) DO UPDATE SET name = EXCLUDED.name
RETURNING id, direction, name, emoji, color, sort_order, is_active, created_at`,
				string(dir),
				name,
				emoji,
				domain.CleanText(in.Color),
				sortOrder,
			).Scan(&created.ID, &created.Direction, &created.Name, &created.Emoji, &created.Color, &created.SortOrder, &created.IsActive, &created.CreatedAt); err != nil {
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
			var created domain.Account
			if err := tx.QueryRowContext(
				ctx,
				`INSERT INTO accounts (name, default_currency, sort_order, is_active)
VALUES ($1, $2, $3, TRUE)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING id, name, default_currency, sort_order, is_active, created_at`,
				name,
				cur,
				sortOrder,
			).Scan(&created.ID, &created.Name, &created.DefaultCurrency, &created.SortOrder, &created.IsActive, &created.CreatedAt); err != nil {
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
			var created domain.Category
			if err := tx.QueryRowContext(
				ctx,
				`INSERT INTO categories (direction, name, emoji, color, sort_order, is_active)
VALUES ($1, $2, $3, '#7E8594', $4, TRUE)
RETURNING id, direction, name, emoji, color, sort_order, is_active, created_at`,
				string(dir),
				plain,
				emoji,
				sortOrder,
			).Scan(&created.ID, &created.Direction, &created.Name, &created.Emoji, &created.Color, &created.SortOrder, &created.IsActive, &created.CreatedAt); err != nil {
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
			var created domain.Account
			if err := tx.QueryRowContext(
				ctx,
				`INSERT INTO accounts (name, default_currency, sort_order, is_active)
VALUES ($1, $2, $3, TRUE)
RETURNING id, name, default_currency, sort_order, is_active, created_at`,
				cleaned,
				defaultCur,
				sortOrder,
			).Scan(&created.ID, &created.Name, &created.DefaultCurrency, &created.SortOrder, &created.IsActive, &created.CreatedAt); err != nil {
				return domain.Account{}, err
			}
			accList = append(accList, created)
			result.AccountsCreated++
			return created, nil
		}

		// 3. Optional settings update
		if req.Settings != nil {
			var (
				bookName     string
				trackingDate string
				tripCatID    sql.NullInt64
			)
			if err := tx.QueryRowContext(
				ctx,
				`SELECT book_name, to_char(tracking_start_date, 'YYYY-MM-DD'), default_trip_category_id FROM ledger_settings WHERE id = 1`,
			).Scan(&bookName, &trackingDate, &tripCatID); err != nil {
				return err
			}
			if bn := domain.CleanText(req.Settings.BookName); bn != "" {
				bookName = bn
			}
			if td := domain.CleanText(req.Settings.TrackingStartDate); td != "" {
				if _, err := time.Parse("2006-01-02", td); err != nil {
					return fmt.Errorf("%w: invalid trackingStartDate %q", domain.ErrBadRequest, td)
				}
				trackingDate = td
			}
			var tripCatArg any
			if tripCatID.Valid {
				tripCatArg = tripCatID.Int64
			}
			if catName := domain.CleanText(req.Settings.DefaultTripCategoryName); catName != "" {
				cat, err := resolveOrCreateCategory(domain.DirectionExpense, catName)
				if err != nil {
					return err
				}
				tripCatArg = cat.ID
			}
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE ledger_settings
SET book_name = $1, tracking_start_date = $2::date, default_trip_category_id = $3, updated_at = NOW()
WHERE id = 1`,
				bookName,
				trackingDate,
				tripCatArg,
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
  occurred_at, direction, category_id, amount_cny, account_id,
  source_type, trip_id, note, foreign_amount, foreign_currency, idempotency_key
)
VALUES ($1, $2, $3, $4::numeric(12, 2), $5, 'normal', NULL, $6, $7::numeric(12, 4), $8, $9)
ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING`,
				occurredAt,
				string(dir),
				cat.ID,
				domain.FormatCNYCents(amtCents),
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
  trip_id, occurred_at, category_id, amount_cny, account_id,
  note, foreign_amount, foreign_currency, idempotency_key
)
VALUES ($1, $2, $3, $4::numeric(12, 2), $5, $6, $7::numeric(12, 4), $8, $9)
ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING`,
					tripID,
					occurredAt,
					cat.ID,
					domain.FormatCNYCents(amtCents),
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
			} else if tr.Settlement != nil && (createdAsPendingSettlement || tripStatus != string(domain.TripStatusSettled)) {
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

				var (
					splitCents      int64
					settlementCents int64
				)
				if sRaw := tr.Settlement.SettlementAmountCNY.String(); sRaw != "" {
					sc, err := domain.ParseCNYCents(sRaw)
					if err != nil || sc < 0 {
						return fmt.Errorf("trips[%d].settlement: %w: invalid settlementAmountCny %q", tIdx, domain.ErrBadRequest, sRaw)
					}
					settlementCents = sc
					if spRaw := tr.Settlement.SplitReimbursementCNY.String(); spRaw != "" {
						sp, err := domain.ParseCNYCents(spRaw)
						if err != nil || sp < 0 {
							return fmt.Errorf("trips[%d].settlement: %w: invalid splitReimbursementCny %q", tIdx, domain.ErrBadRequest, spRaw)
						}
						splitCents = sp
					} else if totalCents >= settlementCents {
						splitCents = totalCents - settlementCents
					}
				} else {
					if spRaw := tr.Settlement.SplitReimbursementCNY.String(); spRaw != "" {
						sp, err := domain.ParseCNYCents(spRaw)
						if err != nil || sp < 0 {
							return fmt.Errorf("trips[%d].settlement: %w: invalid splitReimbursementCny %q", tIdx, domain.ErrBadRequest, spRaw)
						}
						splitCents = sp
					}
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
				if err := tx.QueryRowContext(
					ctx,
					`INSERT INTO transactions (
  occurred_at, direction, category_id, amount_cny, account_id,
  source_type, trip_id, note
)
VALUES ($1, 'expense', $2, $3::numeric(12, 2), NULL, 'trip_settlement', $4, $5)
RETURNING id`,
					occurredAt,
					catID,
					domain.FormatCNYCents(settlementCents),
					tripID,
					txNote,
				).Scan(&txID); err != nil {
					return fmt.Errorf("trips[%d].settlement: %w", tIdx, mapPGError(err, "trip settlement failed"))
				}

				if _, err := tx.ExecContext(
					ctx,
					`UPDATE trips
SET status = 'settled',
    split_reimbursement_cny = $1::numeric(12, 2),
    split_note = $2,
    settlement_amount_cny = $3::numeric(12, 2),
    settlement_transaction_id = $4,
    settled_at = $5
WHERE id = $6`,
					domain.FormatCNYCents(splitCents),
					domain.CleanText(tr.Settlement.SplitNote),
					domain.FormatCNYCents(settlementCents),
					txID,
					occurredAt,
					tripID,
				); err != nil {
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

func (s *Store) ExportFullBackup(ctx context.Context, versionStr string, timezone string) (domain.FullBackupExport, error) {
	settings, err := s.GetSettings(ctx)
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
	tripRows, err := s.queryContext(
		ctx,
		`SELECT
  id, name, status, note,
  split_reimbursement_cny::numeric(12, 2)::text,
  split_note,
  settlement_amount_cny::numeric(12, 2)::text,
  settlement_transaction_id,
  settled_at,
  created_at
FROM trips
ORDER BY id ASC`,
	)
	if err != nil {
		return domain.FullBackupExport{}, err
	}
	defer tripRows.Close()

	trips := make([]domain.Trip, 0, 16)
	for tripRows.Next() {
		var (
			tr             domain.Trip
			settlementAmt  sql.NullString
			settlementTxID sql.NullInt64
			settledAt      sql.NullTime
		)
		if err := tripRows.Scan(
			&tr.ID, &tr.Name, &tr.Status, &tr.Note,
			&tr.SplitReimbursementCNY, &tr.SplitNote,
			&settlementAmt, &settlementTxID, &settledAt, &tr.CreatedAt,
		); err != nil {
			return domain.FullBackupExport{}, err
		}
		if settlementAmt.Valid {
			v := settlementAmt.String
			tr.SettlementAmountCNY = &v
		}
		if settlementTxID.Valid {
			v := settlementTxID.Int64
			tr.SettlementTransactionID = &v
		}
		if settledAt.Valid {
			t := settledAt.Time
			tr.SettledAt = &t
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

	return domain.FullBackupExport{
		ExportedAt:   time.Now().UTC(),
		Version:      versionStr,
		Timezone:     timezone,
		Settings:     settings,
		Categories:   categories,
		Accounts:     accounts,
		Trips:        trips,
		TripExpenses: tripExpenses,
		Transactions: transactions,
	}, nil
}

func loadCategoriesTx(ctx context.Context, tx *sql.Tx) ([]domain.Category, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, direction, name, emoji, color, sort_order, is_active, created_at
FROM categories
ORDER BY direction ASC, sort_order ASC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.Category
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Direction, &c.Name, &c.Emoji, &c.Color, &c.SortOrder, &c.IsActive, &c.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func loadAccountsTx(ctx context.Context, tx *sql.Tx) ([]domain.Account, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, name, default_currency, sort_order, is_active, created_at
FROM accounts
ORDER BY sort_order ASC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.Account
	for rows.Next() {
		var a domain.Account
		if err := rows.Scan(&a.ID, &a.Name, &a.DefaultCurrency, &a.SortOrder, &a.IsActive, &a.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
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
	if amtClean == "" && curClean == "" {
		return nil, nil, nil
	}
	if amtClean == "" && curClean != "" {
		return nil, nil, nil
	}
	if amtClean != "" && curClean == "" {
		return nil, nil, fmt.Errorf("%w: foreignCurrency is required when foreignAmount is set", domain.ErrBadRequest)
	}
	units, err := domain.ParseForeignUnits(amtClean)
	if err != nil || units <= 0 {
		return nil, nil, fmt.Errorf("%w: invalid foreignAmount %q", domain.ErrBadRequest, amountRaw)
	}
	return domain.FormatForeignUnits(units), curClean, nil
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
