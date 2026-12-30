package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"kakeibo/backend/internal/domain"
)

type IngestKey struct {
	CallerID    int64
	Key         string
	RequestHash [32]byte
}

type IngestReceipt struct {
	TransactionID int64
	TripID        int64
	ExpenseID     int64
	Duplicate     bool
}

// LookupIngest runs before resolving mutable category, account or active trip names.
func (s *Store) LookupIngest(ctx context.Context, key IngestKey) (IngestReceipt, error) {
	if key.Key == "" {
		return IngestReceipt{}, nil
	}
	return lookupIngest(ctx, s.db, key)
}

func lookupIngest(ctx context.Context, q querier, key IngestKey) (IngestReceipt, error) {
	var hash []byte
	var receipt IngestReceipt
	err := q.QueryRowContext(ctx, `
SELECT r.request_hash, COALESCE(r.transaction_id, 0), COALESCE(e.trip_id, 0), COALESCE(e.id, 0)
FROM ingest_requests r
LEFT JOIN trip_expenses e ON e.id = r.trip_expense_id
WHERE r.caller_id = $1 AND r.idempotency_key = $2`, key.CallerID, key.Key).
		Scan(&hash, &receipt.TransactionID, &receipt.TripID, &receipt.ExpenseID)
	if errors.Is(err, sql.ErrNoRows) {
		return IngestReceipt{}, nil
	}
	if err != nil {
		return IngestReceipt{}, err
	}
	if !bytes.Equal(hash, key.RequestHash[:]) {
		return IngestReceipt{}, fmt.Errorf("%w: 该幂等键已用于其他记账内容", domain.ErrConflict)
	}
	if receipt.TransactionID == 0 && receipt.ExpenseID == 0 {
		return IngestReceipt{}, fmt.Errorf("%w: 该幂等键对应的记录已删除", domain.ErrConflict)
	}
	receipt.Duplicate = true
	return receipt, nil
}

// CreateIngest claims the key and writes its result in one transaction. A concurrent
// retry waits on the unique constraint and sees the winner in the next statement.
func (s *Store) CreateIngest(ctx context.Context, key IngestKey, tripMode domain.IngestTripMode, in TransactionInput) (IngestReceipt, error) {
	if in.AccountID == nil {
		return IngestReceipt{}, fmt.Errorf("%w: 请选择账户", domain.ErrBadRequest)
	}
	mode := tripMode.Canonical()
	var receipt IngestReceipt
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if key.Key != "" {
			res, err := tx.ExecContext(ctx, `
INSERT INTO ingest_requests (caller_id, idempotency_key, request_hash)
VALUES ($1, $2, $3) ON CONFLICT (caller_id, idempotency_key) DO NOTHING`,
				key.CallerID, key.Key, key.RequestHash[:])
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n == 0 {
				receipt, err = lookupIngest(ctx, tx, key)
				return err
			}

			// Older keys have no owner or request hash. Never replay their contents
			// or silently create a second entry when upgrading an existing ledger.
			var unscoped bool
			if err := tx.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM transactions WHERE idempotency_key = $1)
    OR EXISTS (SELECT 1 FROM trip_expenses WHERE idempotency_key = $1)`, key.Key).Scan(&unscoped); err != nil {
				return err
			}
			if unscoped {
				return fmt.Errorf("%w: 该幂等键已存在且无法确认归属，请先核对账本", domain.ErrConflict)
			}
		}

		if mode == domain.IngestTripModeTrue || (mode == domain.IngestTripModeAuto && in.Direction == domain.DirectionExpense) {
			err := tx.QueryRowContext(ctx, "SELECT id FROM trips WHERE status = 'ongoing' FOR UPDATE").Scan(&receipt.TripID)
			if errors.Is(err, sql.ErrNoRows) {
				if mode == domain.IngestTripModeTrue {
					return fmt.Errorf("%w: 当前没有进行中的旅行，无法记入旅行账本，请先新建旅行", domain.ErrBadRequest)
				}
			} else if err != nil {
				return err
			}
		}

		// Per-table keys are reserved for imports and direct ledger writes.
		var err error
		if receipt.TripID != 0 {
			receipt.ExpenseID, err = insertTripExpense(ctx, tx, receipt.TripID, TripExpenseInput{
				OccurredAt: in.OccurredAt, CategoryID: in.CategoryID,
				AmountCNY: in.AmountCNY, FeeCNY: in.FeeCNY, AccountID: *in.AccountID, Note: in.Note,
				ForeignAmount: in.ForeignAmount, ForeignCurrency: in.ForeignCurrency,
			}, "")
		} else {
			receipt.TransactionID, err = insertTransaction(ctx, tx, in, "")
		}
		if err != nil {
			return mapPGError(err, "invalid ingest parameters")
		}
		if key.Key == "" {
			return nil
		}
		_, err = tx.ExecContext(ctx, `
UPDATE ingest_requests SET transaction_id = NULLIF($3::bigint, 0), trip_expense_id = NULLIF($4::bigint, 0)
WHERE caller_id = $1 AND idempotency_key = $2`, key.CallerID, key.Key, receipt.TransactionID, receipt.ExpenseID)
		return err
	})
	return receipt, err
}
