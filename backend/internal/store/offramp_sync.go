package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
)

// ListOfframpLedgerSyncRows fetches raw expense rows from transactions (excluding
// trip_settlement) and optionally trip_expenses inside a consistent read snapshot.
func (s *Store) ListOfframpLedgerSyncRows(
	ctx context.Context,
	accountID int64,
	startTime time.Time,
	endTime time.Time,
	includeTrips bool,
	loc *time.Location,
) ([]domain.OfframpLedgerSyncRawRow, error) {
	if loc == nil {
		loc = time.UTC
	}
	var rawItems []domain.OfframpLedgerSyncRawRow
	err := s.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		txRows, err := queryRows(
			ctx,
			tx,
			`SELECT t.id, t.occurred_at, c.name, c.emoji, t.amount_cny::numeric(12, 2)::text,
  t.fee_cny::numeric(12, 2)::text, t.foreign_amount::text, t.foreign_currency, t.note
FROM transactions t
JOIN categories c ON c.id = t.category_id
WHERE t.direction = 'expense'
  AND t.source_type <> 'trip_settlement'
  AND t.account_id = ?
  AND t.occurred_at >= ?
  AND t.occurred_at < ?
ORDER BY t.occurred_at ASC, t.id ASC`,
			accountID, startTime.UTC(), endTime.UTC(),
		)
		if err != nil {
			return fmt.Errorf("query transactions for ledger sync: %w", err)
		}
		defer txRows.Close()
		for txRows.Next() {
			var (
				id                   int64
				occurredAt           time.Time
				catName, emoji       string
				amtCNY, feeCNY, note string
				fAmt, fCur           sql.NullString
			)
			if err := txRows.Scan(&id, &occurredAt, &catName, &emoji, &amtCNY, &feeCNY, &fAmt, &fCur, &note); err != nil {
				return err
			}
			rawItems = append(rawItems, domain.OfframpLedgerSyncRawRow{
				OccurredAt: occurredAt,
				LocalDate:  occurredAt.In(loc).Format("2006-01-02"),
				Item: domain.OfframpLedgerSyncItem{
					Source:          "transaction",
					ID:              id,
					OccurredAt:      occurredAt.UTC().Format(time.RFC3339),
					CategoryName:    catName,
					CategoryEmoji:   emoji,
					AmountCNY:       amtCNY,
					FeeCNY:          feeCNY,
					ForeignAmount:   nullStrPtr(fAmt),
					ForeignCurrency: nullStrPtr(fCur),
					Note:            note,
				},
			})
		}
		if err := txRows.Err(); err != nil {
			return err
		}

		if !includeTrips {
			return nil
		}

		tripRows, err := queryRows(
			ctx,
			tx,
			`SELECT te.id, te.trip_id, tr.name, te.occurred_at, c.name, c.emoji,
  te.amount_cny::numeric(12, 2)::text, te.fee_cny::numeric(12, 2)::text, te.foreign_amount::text, te.foreign_currency, te.note
FROM trip_expenses te
JOIN trips tr ON tr.id = te.trip_id
JOIN categories c ON c.id = te.category_id
WHERE te.account_id = ?
  AND te.occurred_at >= ?
  AND te.occurred_at < ?
ORDER BY te.occurred_at ASC, te.id ASC`,
			accountID, startTime.UTC(), endTime.UTC(),
		)
		if err != nil {
			return fmt.Errorf("query trip_expenses for ledger sync: %w", err)
		}
		defer tripRows.Close()
		for tripRows.Next() {
			var (
				id, tripID           int64
				tripName             string
				occurredAt           time.Time
				catName, emoji       string
				amtCNY, feeCNY, note string
				fAmt, fCur           sql.NullString
			)
			if err := tripRows.Scan(&id, &tripID, &tripName, &occurredAt, &catName, &emoji, &amtCNY, &feeCNY, &fAmt, &fCur, &note); err != nil {
				return err
			}
			tid := tripID
			rawItems = append(rawItems, domain.OfframpLedgerSyncRawRow{
				OccurredAt: occurredAt,
				LocalDate:  occurredAt.In(loc).Format("2006-01-02"),
				Item: domain.OfframpLedgerSyncItem{
					Source:          "trip_expense",
					ID:              id,
					OccurredAt:      occurredAt.UTC().Format(time.RFC3339),
					TripID:          &tid,
					TripName:        tripName,
					CategoryName:    catName,
					CategoryEmoji:   emoji,
					AmountCNY:       amtCNY,
					FeeCNY:          feeCNY,
					ForeignAmount:   nullStrPtr(fAmt),
					ForeignCurrency: nullStrPtr(fCur),
					Note:            note,
				},
			})
		}
		return tripRows.Err()
	})
	return rawItems, err
}
