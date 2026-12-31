package store

import (
	"context"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
)

// One statement gives both sources the same snapshot. The domain layer sorts
// the combined rows by instant, source and id before building the preview.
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
	rows, err := s.queryContext(ctx, `WITH expenses AS (
  SELECT 'transaction' AS source, id, NULL::bigint AS trip_id, '' AS trip_name,
         occurred_at, category_id, amount_cny, fee_cny, foreign_amount, foreign_currency, note
  FROM transactions
  WHERE direction = 'expense' AND source_type <> 'trip_settlement'
    AND account_id = $1 AND occurred_at >= $2 AND occurred_at < $3
  UNION ALL
  SELECT 'trip_expense', e.id, e.trip_id, tr.name,
         e.occurred_at, e.category_id, e.amount_cny, e.fee_cny, e.foreign_amount, e.foreign_currency, e.note
  FROM trip_expenses e
  JOIN trips tr ON tr.id = e.trip_id
  WHERE $4 AND e.account_id = $1 AND e.occurred_at >= $2 AND e.occurred_at < $3
)
SELECT e.source, e.id, e.trip_id, e.trip_name, e.occurred_at, c.name, c.emoji,
       e.amount_cny::text, e.fee_cny::text, e.foreign_amount::text, e.foreign_currency, e.note
FROM expenses e JOIN categories c ON c.id = e.category_id`,
		accountID, startTime.UTC(), endTime.UTC(), includeTrips)
	if err != nil {
		return nil, fmt.Errorf("query expenses for ledger sync: %w", err)
	}
	return collectRows(rows, 0, func(row rowScanner) (domain.OfframpLedgerSyncRawRow, error) {
		var raw domain.OfframpLedgerSyncRawRow
		item := &raw.Item
		err := row.Scan(&item.Source, &item.ID, &item.TripID, &item.TripName, &raw.OccurredAt,
			&item.CategoryName, &item.CategoryEmoji, &item.AmountCNY, &item.FeeCNY,
			&item.ForeignAmount, &item.ForeignCurrency, &item.Note)
		if err != nil {
			return raw, err
		}
		raw.LocalDate = raw.OccurredAt.In(loc).Format(time.DateOnly)
		item.OccurredAt = raw.OccurredAt.UTC().Format(time.RFC3339)
		return raw, nil
	})
}
