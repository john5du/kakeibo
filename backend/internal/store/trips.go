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
  e.fee_cny::numeric(12, 2)::text,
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

func scanTripExpense(scanner rowScanner) (domain.TripExpense, error) {
	var item domain.TripExpense
	if err := scanner.Scan(
		&item.ID,
		&item.TripID,
		&item.OccurredAt,
		&item.CategoryID,
		&item.CategoryName,
		&item.CategoryEmoji,
		&item.CategoryColor,
		&item.AmountCNY,
		&item.FeeCNY,
		&item.AccountID,
		&item.AccountName,
		&item.Note,
		&item.ForeignAmount,
		&item.ForeignCurrency,
		&item.IdempotencyKey,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return domain.TripExpense{}, err
	}
	if item.ForeignAmount != nil {
		*item.ForeignAmount = formatForeignAmount(*item.ForeignAmount)
	}
	return item, nil
}

const tripColumns = `tr.id, tr.name, tr.status, tr.note,
  tr.split_reimbursement_cny::numeric(12, 2)::text, tr.split_note,
  tr.settlement_amount_cny::numeric(12, 2)::text, tr.settlement_transaction_id,
  tr.settled_at, tr.created_at`

const tripSelect = `SELECT ` + tripColumns + ` FROM trips tr`

// Summary queries append aggregates after the same trip columns used for backups.
func scanTrip(row rowScanner, aggregates ...any) (domain.Trip, error) {
	var trip domain.Trip
	fields := []any{
		&trip.ID, &trip.Name, &trip.Status, &trip.Note,
		&trip.SplitReimbursementCNY, &trip.SplitNote,
		&trip.SettlementAmountCNY, &trip.SettlementTransactionID,
		&trip.SettledAt, &trip.CreatedAt,
	}
	err := row.Scan(append(fields, aggregates...)...)
	return trip, err
}

func (s *Store) GetTrip(ctx context.Context, tripID int64) (domain.Trip, error) {
	trip, err := scanTrip(s.queryRowContext(ctx, tripSelect+` WHERE tr.id = ?`, tripID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Trip{}, fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
	}
	return trip, err
}

func (s *Store) FindOngoingTrip(ctx context.Context) (domain.Trip, bool, error) {
	// uq_trips_single_ongoing guarantees at most one match.
	trip, err := scanTrip(s.queryRowContext(ctx, tripSelect+` WHERE tr.status = 'ongoing'`))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Trip{}, false, nil
	}
	return trip, err == nil, err
}

func (s *Store) CreateTrip(ctx context.Context, name string, note string) (domain.TripSummary, error) {
	if active, found, err := s.FindOngoingTrip(ctx); err != nil {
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
		var status domain.TripStatus
		if err := tx.QueryRowContext(ctx, `SELECT status FROM trips WHERE id = $1 FOR UPDATE`, tripID).Scan(&status); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
			}
			return err
		}

		if status == domain.TripStatusSettled {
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
	return listTripExpenses(ctx, s.db, tripID, order)
}

func listTripExpenses(ctx context.Context, q querier, tripID int64, order string) ([]domain.TripExpense, error) {
	orderClause := "ORDER BY e.occurred_at DESC, e.id DESC"
	if strings.EqualFold(strings.TrimSpace(order), "asc") {
		orderClause = "ORDER BY e.occurred_at ASC, e.id ASC"
	}

	rows, err := queryRows(ctx, q, tripExpenseSelectColumns+` WHERE e.trip_id = ? `+orderClause, tripID)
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

type TripExpenseInput struct {
	// Quick-add requires the trip to stay active. Explicit edits may backfill
	// a settled trip and trigger a later resync.
	RequireOngoing  bool
	OccurredAt      time.Time
	CategoryID      int64
	AmountCNY       string
	FeeCNY          string
	AccountID       int64
	Note            string
	ForeignAmount   *string
	ForeignCurrency *string
}

func insertTripExpense(ctx context.Context, q querier, tripID int64, in TripExpenseInput, idempotencyKey string) (int64, error) {
	var id int64
	err := q.QueryRowContext(
		ctx,
		rebind(`WITH target AS (
  SELECT id FROM trips
  WHERE id = ? AND (NOT ? OR status = 'ongoing')
  FOR SHARE
)
INSERT INTO trip_expenses (
  trip_id, occurred_at, category_id, amount_cny, fee_cny, account_id,
  note, foreign_amount, foreign_currency, idempotency_key
)
SELECT id, ?, ?, ?::numeric(12, 2), ?::numeric(12, 2), ?, ?, ?::numeric(12, 4), ?, NULLIF(?, '')
FROM target
ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
RETURNING id`),
		tripID,
		in.RequireOngoing,
		in.OccurredAt,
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

func (s *Store) CreateTripExpense(ctx context.Context, tripID int64, in TripExpenseInput, idempotencyKey string) (domain.TripExpense, bool, error) {
	// The unique index arbitrates simultaneous retries. Only replay an entry
	// when it belongs to this trip, never a different trip sharing the key.
	id, err := insertTripExpense(ctx, s.db, tripID, in, idempotencyKey)
	if errors.Is(err, sql.ErrNoRows) {
		if idempotencyKey != "" {
			existing, found, err := s.GetTripExpenseByIdempotencyKey(ctx, idempotencyKey)
			if err != nil {
				return domain.TripExpense{}, false, err
			}
			if found {
				if existing.TripID != tripID {
					return domain.TripExpense{}, false, fmt.Errorf("%w: 该幂等键无法匹配当前旅行明细", domain.ErrConflict)
				}
				return existing, true, nil
			}
		}
		if in.RequireOngoing {
			return domain.TripExpense{}, false, fmt.Errorf("%w: 当前旅行已结束，请确认后重新记账", domain.ErrConflict)
		}
		return domain.TripExpense{}, false, fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
	}
	if err != nil {
		return domain.TripExpense{}, false, mapPGError(err, "invalid trip expense parameters")
	}

	created, err := s.GetTripExpenseByID(ctx, tripID, id)
	return created, false, err
}

func (s *Store) UpdateTripExpense(ctx context.Context, tripID int64, expenseID int64, in TripExpenseInput) (domain.TripExpense, error) {
	res, err := s.execContext(
		ctx,
		`UPDATE trip_expenses
SET occurred_at = ?,
    category_id = ?,
    amount_cny = ?::numeric(12, 2),
    fee_cny = ?::numeric(12, 2),
    account_id = ?,
    note = ?,
    foreign_amount = ?::numeric(12, 4),
    foreign_currency = ?,
    updated_at = NOW()
WHERE trip_id = (SELECT id FROM trips WHERE id = ? FOR SHARE) AND id = ?`,
		in.OccurredAt,
		in.CategoryID,
		in.AmountCNY,
		defaultZeroCNY(in.FeeCNY),
		in.AccountID,
		in.Note,
		nullableStringArg(in.ForeignAmount),
		nullableStringArg(in.ForeignCurrency),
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
	res, err := s.execContext(ctx, `DELETE FROM trip_expenses WHERE trip_id = (SELECT id FROM trips WHERE id = ? FOR SHARE) AND id = ?`, tripID, expenseID)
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
	RequireOngoing          bool
	SplitReimbursementCents *int64
	SplitNote               *string
	OccurredAt              *time.Time
	CategoryID              *int64
	Note                    *string
	Now                     time.Time
}

func tripExpenseTotals(ctx context.Context, tx *sql.Tx, tripID int64) (int64, sql.NullTime, error) {
	var cents int64
	var lastExpenseAt sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT (COALESCE(SUM(amount_cny), 0) * 100)::bigint, MAX(occurred_at)
FROM trip_expenses
WHERE trip_id = $1`, tripID).Scan(&cents, &lastExpenseAt)
	return cents, lastExpenseAt, err
}

const insertSettlementSQL = `INSERT INTO transactions (
  occurred_at, direction, category_id, amount_cny, account_id,
  source_type, trip_id, note
)
VALUES ($1, 'expense', $2, $3::numeric(12, 2), NULL, 'trip_settlement', $4, $5)
RETURNING id`

// Historical imports supply the original settlement time. Live settlements use the database clock.
const markTripSettledSQL = `UPDATE trips
SET status = 'settled',
    split_reimbursement_cny = $1::numeric(12, 2),
    split_note = $2,
    settlement_amount_cny = $3::numeric(12, 2),
    settlement_transaction_id = $4,
    settled_at = COALESCE($5::timestamptz, NOW())
WHERE id = $6`

// changeTripSettlement locks the same parent row as expense writes. Capture the
// pre-change state for the audit log and read the response before committing.
func (s *Store) changeTripSettlement(ctx context.Context, tripID int64, apply func(*sql.Tx, domain.Trip) error) (domain.TripDetail, domain.Trip, error) {
	var before domain.Trip
	var detail domain.TripDetail
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		before, err = scanTrip(tx.QueryRowContext(ctx, tripSelect+` WHERE tr.id = $1 FOR UPDATE`, tripID))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: trip %d not found", domain.ErrNotFound, tripID)
		}
		if err != nil {
			return err
		}
		if err := apply(tx, before); err != nil {
			return err
		}
		detail, err = getTripDetail(ctx, tx, tripID, "desc")
		return err
	})
	return detail, before, err
}

// SettleTrip settles an ongoing trip or resyncs a previously posted settlement.
func (s *Store) SettleTrip(ctx context.Context, tripID int64, in SettleTripInput) (domain.TripDetail, domain.Trip, error) {
	return s.changeTripSettlement(ctx, tripID, func(tx *sql.Tx, trip domain.Trip) error {
		if in.RequireOngoing && trip.Status != domain.TripStatusOngoing {
			return fmt.Errorf("%w: 当前旅行已结束，无需重复结账", domain.ErrConflict)
		}
		totalCents, lastExpenseAt, err := tripExpenseTotals(ctx, tx, tripID)
		if err != nil {
			return err
		}

		splitCents, err := domain.ParseCNYCents(trip.SplitReimbursementCNY)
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

		if netCents > domain.MaxCNYCents {
			return fmt.Errorf("%w: 旅行入主账金额超过单笔金额上限", domain.ErrBadRequest)
		}

		splitNote := trip.SplitNote
		if in.SplitNote != nil {
			splitNote = *in.SplitNote
		}

		// Determine settlement category, occurred_at, and note.
		var existingTxCatID int64
		var existingTxTime time.Time
		var existingTxNote string
		hasExistingTx := trip.SettlementTransactionID != nil
		var txID int64
		if hasExistingTx {
			txID = *trip.SettlementTransactionID
			err := tx.QueryRowContext(ctx, `SELECT category_id, occurred_at, note FROM transactions
WHERE id = $1 AND trip_id = $2 AND source_type = 'trip_settlement' FOR UPDATE`, txID, tripID).
				Scan(&existingTxCatID, &existingTxTime, &existingTxNote)
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: 旅行关联的结账流水不匹配", domain.ErrConflict)
			}
			if err != nil {
				return err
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

		txNote := trip.Name
		if in.Note != nil && *in.Note != "" {
			txNote = *in.Note
		} else if hasExistingTx && existingTxNote != "" {
			txNote = existingTxNote
		}

		splitStr := domain.FormatCNYCents(splitCents)
		netStr := domain.FormatCNYCents(netCents)

		if hasExistingTx {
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
				txID,
				tripID,
			); err != nil {
				return mapPGError(err, "update settlement transaction failed")
			}
		} else if err := tx.QueryRowContext(ctx, insertSettlementSQL,
			occurredAt, categoryID, netStr, tripID, txNote).Scan(&txID); err != nil {
			return mapPGError(err, "trip already has a settlement transaction")
		}

		_, err = tx.ExecContext(ctx, markTripSettledSQL, splitStr, splitNote, netStr, txID, nil, tripID)
		return err
	})
}

// UnsettleTrip removes the main ledger settlement and restores ongoing status.
func (s *Store) UnsettleTrip(ctx context.Context, tripID int64) (domain.TripDetail, domain.Trip, error) {
	return s.changeTripSettlement(ctx, tripID, func(tx *sql.Tx, trip domain.Trip) error {
		if trip.Status != domain.TripStatusSettled {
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

		// uq_transactions_trip_id permits at most one settlement for this trip.
		_, err := tx.ExecContext(ctx, `DELETE FROM transactions
WHERE trip_id = $1 AND source_type = 'trip_settlement'`, tripID)
		return err
	})
}
