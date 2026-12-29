package store

import (
	"context"
	"database/sql"
	"errors"

	"kakeibo/backend/internal/domain"
)

// GetSettings returns the singleton ledger_settings row (id=1).
func (s *Store) GetSettings(ctx context.Context) (domain.LedgerSettings, error) {
	var (
		out         domain.LedgerSettings
		tripCatID   sql.NullInt64
		trackingStr string
	)
	err := s.queryRowContext(
		ctx,
		`SELECT id, book_name, to_char(tracking_start_date, 'YYYY-MM-DD'), base_currency, default_trip_category_id, updated_at
FROM ledger_settings
WHERE id = 1`,
	).Scan(&out.ID, &out.BookName, &trackingStr, &out.BaseCurrency, &tripCatID, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.LedgerSettings{}, domain.ErrNotFound
		}
		return domain.LedgerSettings{}, err
	}
	out.TrackingStartDate = trackingStr
	if tripCatID.Valid {
		v := tripCatID.Int64
		out.DefaultTripCategoryID = &v
	}
	return out, nil
}

// ListCategories returns all categories ordered by direction, sort_order, and id.
func (s *Store) ListCategories(ctx context.Context, direction string, includeInactive bool) ([]domain.Category, error) {
	query := `SELECT id, direction, name, emoji, color, sort_order, is_active, created_at
FROM categories
WHERE 1 = 1`
	args := make([]any, 0, 2)
	if direction != "" {
		query += ` AND direction = ?`
		args = append(args, direction)
	}
	if !includeInactive {
		query += ` AND is_active = TRUE`
	}
	query += ` ORDER BY direction ASC, sort_order ASC, id ASC`

	rows, err := s.queryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Category, 0, 16)
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Direction, &c.Name, &c.Emoji, &c.Color, &c.SortOrder, &c.IsActive, &c.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

// ListAccounts returns all accounts ordered by sort_order and id.
func (s *Store) ListAccounts(ctx context.Context, includeInactive bool) ([]domain.Account, error) {
	query := `SELECT id, name, default_currency, sort_order, is_active, created_at
FROM accounts`
	if !includeInactive {
		query += ` WHERE is_active = TRUE`
	}
	query += ` ORDER BY sort_order ASC, id ASC`

	rows, err := s.queryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Account, 0, 8)
	for rows.Next() {
		var a domain.Account
		if err := rows.Scan(&a.ID, &a.Name, &a.DefaultCurrency, &a.SortOrder, &a.IsActive, &a.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

// VerifyAndTouchAPITokenHash checks whether an active api_tokens row matches the
// given SHA-256 hex digest and updates its last_used_at timestamp.
func (s *Store) VerifyAndTouchAPITokenHash(ctx context.Context, tokenHash string) (bool, error) {
	var id int64
	err := s.queryRowContext(
		ctx,
		`UPDATE api_tokens
SET last_used_at = NOW()
WHERE token_hash = ? AND is_active = TRUE
RETURNING id`,
		tokenHash,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return id > 0, nil
}
