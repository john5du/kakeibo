package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
)

// GetSettings returns the singleton ledger_settings row (id=1) with
// TrackingStartDate dynamically derived from the earliest recorded entry
// across main transactions and trip expenses in loc (nil when empty).
func (s *Store) GetSettings(ctx context.Context, loc *time.Location) (domain.LedgerSettings, error) {
	if loc == nil {
		loc = time.UTC
	}
	var (
		out       domain.LedgerSettings
		tripCatID sql.NullInt64
		earliest  sql.NullTime
	)
	err := s.queryRowContext(
		ctx,
		`SELECT
  id,
  book_name,
  base_currency,
  default_trip_category_id,
  updated_at,
  LEAST(
    (SELECT MIN(occurred_at) FROM transactions),
    (SELECT MIN(occurred_at) FROM trip_expenses)
  ) AS earliest_occurred_at
FROM ledger_settings
WHERE id = 1`,
	).Scan(&out.ID, &out.BookName, &out.BaseCurrency, &tripCatID, &out.UpdatedAt, &earliest)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.LedgerSettings{}, domain.ErrNotFound
		}
		return domain.LedgerSettings{}, err
	}
	if earliest.Valid {
		formatted := earliest.Time.In(loc).Format("2006-01-02")
		out.TrackingStartDate = &formatted
	}
	if tripCatID.Valid {
		v := tripCatID.Int64
		out.DefaultTripCategoryID = &v
	}
	return out, nil
}

type UpdateSettingsInput struct {
	BookName              string
	BaseCurrency          string
	DefaultTripCategoryID *int64
}

func (s *Store) UpdateSettings(ctx context.Context, in UpdateSettingsInput, loc *time.Location) (domain.LedgerSettings, error) {
	var tripCatArg any
	if in.DefaultTripCategoryID != nil {
		tripCatArg = *in.DefaultTripCategoryID
	}
	_, err := s.execContext(
		ctx,
		`UPDATE ledger_settings
SET book_name = ?,
    base_currency = ?,
    default_trip_category_id = ?,
    updated_at = NOW()
WHERE id = 1`,
		in.BookName,
		in.BaseCurrency,
		tripCatArg,
	)
	if err != nil {
		return domain.LedgerSettings{}, mapPGError(err, "invalid default trip category")
	}
	return s.GetSettings(ctx, loc)
}

// ListCategories returns categories ordered by direction, sort_order, and id.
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

func (s *Store) GetCategoryByID(ctx context.Context, id int64) (domain.Category, error) {
	var c domain.Category
	err := s.queryRowContext(
		ctx,
		`SELECT id, direction, name, emoji, color, sort_order, is_active, created_at
FROM categories
WHERE id = ?`,
		id,
	).Scan(&c.ID, &c.Direction, &c.Name, &c.Emoji, &c.Color, &c.SortOrder, &c.IsActive, &c.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Category{}, fmt.Errorf("%w: category %d not found", domain.ErrNotFound, id)
		}
		return domain.Category{}, err
	}
	return c, nil
}

type CreateCategoryInput struct {
	Direction domain.Direction
	Name      string
	Emoji     string
	Color     string
	SortOrder *int
	IsActive  bool
}

func (s *Store) CreateCategory(ctx context.Context, in CreateCategoryInput) (domain.Category, error) {
	sortOrder := 0
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
	} else {
		var maxOrder int
		if err := s.queryRowContext(
			ctx,
			`SELECT COALESCE(MAX(sort_order), 0) FROM categories WHERE direction = ?`,
			string(in.Direction),
		).Scan(&maxOrder); err != nil {
			return domain.Category{}, err
		}
		sortOrder = maxOrder + 10
	}

	var c domain.Category
	err := s.queryRowContext(
		ctx,
		`INSERT INTO categories (direction, name, emoji, color, sort_order, is_active)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id, direction, name, emoji, color, sort_order, is_active, created_at`,
		string(in.Direction),
		in.Name,
		in.Emoji,
		in.Color,
		sortOrder,
		in.IsActive,
	).Scan(&c.ID, &c.Direction, &c.Name, &c.Emoji, &c.Color, &c.SortOrder, &c.IsActive, &c.CreatedAt)
	if err != nil {
		return domain.Category{}, mapPGError(err, "category name already exists for this direction")
	}
	return c, nil
}

type UpdateCategoryInput struct {
	Name      string
	Emoji     string
	Color     string
	SortOrder int
	IsActive  bool
}

func (s *Store) UpdateCategory(ctx context.Context, id int64, in UpdateCategoryInput) (domain.Category, error) {
	var c domain.Category
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(
			ctx,
			rebind(`UPDATE categories
SET name = ?, emoji = ?, color = ?, sort_order = ?, is_active = ?
WHERE id = ?
RETURNING id, direction, name, emoji, color, sort_order, is_active, created_at`),
			in.Name,
			in.Emoji,
			in.Color,
			in.SortOrder,
			in.IsActive,
			id,
		).Scan(&c.ID, &c.Direction, &c.Name, &c.Emoji, &c.Color, &c.SortOrder, &c.IsActive, &c.CreatedAt)
		if err == nil && !in.IsActive {
			result, err := tx.ExecContext(ctx, `UPDATE recurring_rules SET next_month = NULL WHERE category_id = $1 AND next_month IS NOT NULL`, id)
			if err != nil {
				return err
			}
			c.PausedRecurringRules, err = result.RowsAffected()
			return err
		}
		return err
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Category{}, fmt.Errorf("%w: category %d not found", domain.ErrNotFound, id)
		}
		return domain.Category{}, mapPGError(err, "category name already exists for this direction")
	}
	return c, nil
}

func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	var refCount int
	if err := s.queryRowContext(
		ctx,
		`SELECT (
  (SELECT COUNT(1) FROM recurring_rules WHERE category_id = ?) +
  (SELECT COUNT(1) FROM transactions WHERE category_id = ?) +
  (SELECT COUNT(1) FROM trip_expenses WHERE category_id = ?) +
  (SELECT COUNT(1) FROM ledger_settings WHERE default_trip_category_id = ?)
)`,
		id,
		id,
		id,
		id,
	).Scan(&refCount); err != nil {
		return err
	}
	if refCount > 0 {
		return fmt.Errorf("%w: 该分类已被流水、自动记账或账本配置引用，请先解除关联或停用分类", domain.ErrConflict)
	}

	res, err := s.execContext(ctx, `DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return mapPGError(err, "category is still referenced")
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: category %d not found", domain.ErrNotFound, id)
	}
	return nil
}

func (s *Store) ReorderCategories(ctx context.Context, direction domain.Direction, ids []int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for idx, id := range ids {
			order := (idx + 1) * 10
			res, err := tx.ExecContext(
				ctx,
				`UPDATE categories SET sort_order = $1 WHERE id = $2 AND direction = $3`,
				order,
				id,
				string(direction),
			)
			if err != nil {
				return err
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if affected == 0 {
				return fmt.Errorf("%w: category %d not found in direction %s", domain.ErrNotFound, id, direction)
			}
		}
		return nil
	})
}

// ListAccounts returns accounts ordered by sort_order and id.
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

func (s *Store) GetAccountByID(ctx context.Context, id int64) (domain.Account, error) {
	var a domain.Account
	err := s.queryRowContext(
		ctx,
		`SELECT id, name, default_currency, sort_order, is_active, created_at
FROM accounts
WHERE id = ?`,
		id,
	).Scan(&a.ID, &a.Name, &a.DefaultCurrency, &a.SortOrder, &a.IsActive, &a.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Account{}, fmt.Errorf("%w: account %d not found", domain.ErrNotFound, id)
		}
		return domain.Account{}, err
	}
	return a, nil
}

type CreateAccountInput struct {
	Name            string
	DefaultCurrency string
	SortOrder       *int
	IsActive        bool
}

func (s *Store) CreateAccount(ctx context.Context, in CreateAccountInput) (domain.Account, error) {
	sortOrder := 0
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
	} else {
		var maxOrder int
		if err := s.queryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), 0) FROM accounts`).Scan(&maxOrder); err != nil {
			return domain.Account{}, err
		}
		sortOrder = maxOrder + 10
	}

	var a domain.Account
	err := s.queryRowContext(
		ctx,
		`INSERT INTO accounts (name, default_currency, sort_order, is_active)
VALUES (?, ?, ?, ?)
RETURNING id, name, default_currency, sort_order, is_active, created_at`,
		in.Name,
		in.DefaultCurrency,
		sortOrder,
		in.IsActive,
	).Scan(&a.ID, &a.Name, &a.DefaultCurrency, &a.SortOrder, &a.IsActive, &a.CreatedAt)
	if err != nil {
		return domain.Account{}, mapPGError(err, "account name already exists")
	}
	return a, nil
}

type UpdateAccountInput struct {
	Name            string
	DefaultCurrency string
	SortOrder       int
	IsActive        bool
}

func (s *Store) UpdateAccount(ctx context.Context, id int64, in UpdateAccountInput) (domain.Account, error) {
	var a domain.Account
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(
			ctx,
			rebind(`UPDATE accounts
SET name = ?, default_currency = ?, sort_order = ?, is_active = ?
WHERE id = ?
RETURNING id, name, default_currency, sort_order, is_active, created_at`),
			in.Name,
			in.DefaultCurrency,
			in.SortOrder,
			in.IsActive,
			id,
		).Scan(&a.ID, &a.Name, &a.DefaultCurrency, &a.SortOrder, &a.IsActive, &a.CreatedAt)
		if err == nil && !in.IsActive {
			result, err := tx.ExecContext(ctx, `UPDATE recurring_rules SET next_month = NULL WHERE account_id = $1 AND next_month IS NOT NULL`, id)
			if err != nil {
				return err
			}
			a.PausedRecurringRules, err = result.RowsAffected()
			return err
		}
		return err
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Account{}, fmt.Errorf("%w: account %d not found", domain.ErrNotFound, id)
		}
		return domain.Account{}, mapPGError(err, "account name already exists")
	}
	return a, nil
}

func (s *Store) DeleteAccount(ctx context.Context, id int64) error {
	var refCount int
	if err := s.queryRowContext(
		ctx,
		`SELECT (
  (SELECT COUNT(1) FROM recurring_rules WHERE account_id = ?) +
  (SELECT COUNT(1) FROM transactions WHERE account_id = ?) +
  (SELECT COUNT(1) FROM trip_expenses WHERE account_id = ?)
)`,
		id,
		id,
		id,
	).Scan(&refCount); err != nil {
		return err
	}
	if refCount > 0 {
		return fmt.Errorf("%w: 该账户已被流水或自动记账引用，请先解除关联或停用账户", domain.ErrConflict)
	}

	res, err := s.execContext(ctx, `DELETE FROM accounts WHERE id = ?`, id)
	if err != nil {
		return mapPGError(err, "account is still referenced")
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: account %d not found", domain.ErrNotFound, id)
	}
	return nil
}

func (s *Store) ReorderAccounts(ctx context.Context, ids []int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for idx, id := range ids {
			order := (idx + 1) * 10
			res, err := tx.ExecContext(ctx, `UPDATE accounts SET sort_order = $1 WHERE id = $2`, order, id)
			if err != nil {
				return err
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if affected == 0 {
				return fmt.Errorf("%w: account %d not found", domain.ErrNotFound, id)
			}
		}
		return nil
	})
}

func (s *Store) ListAPITokens(ctx context.Context) ([]domain.APIToken, error) {
	rows, err := s.queryContext(
		ctx,
		`SELECT id, name, token_prefix, last_used_at, is_active, created_at
FROM api_tokens
ORDER BY is_active DESC, created_at DESC, id DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.APIToken, 0, 8)
	for rows.Next() {
		var (
			tok      domain.APIToken
			lastUsed sql.NullTime
		)
		if err := rows.Scan(&tok.ID, &tok.Name, &tok.TokenPrefix, &lastUsed, &tok.IsActive, &tok.CreatedAt); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			t := lastUsed.Time
			tok.LastUsedAt = &t
		}
		items = append(items, tok)
	}
	return items, rows.Err()
}

func (s *Store) CreateAPIToken(ctx context.Context, name string, tokenPrefix string, tokenHash string) (domain.APIToken, error) {
	var (
		tok      domain.APIToken
		lastUsed sql.NullTime
	)
	err := s.queryRowContext(
		ctx,
		`INSERT INTO api_tokens (name, token_prefix, token_hash, is_active)
VALUES (?, ?, ?, TRUE)
RETURNING id, name, token_prefix, last_used_at, is_active, created_at`,
		name,
		tokenPrefix,
		tokenHash,
	).Scan(&tok.ID, &tok.Name, &tok.TokenPrefix, &lastUsed, &tok.IsActive, &tok.CreatedAt)
	if err != nil {
		return domain.APIToken{}, mapPGError(err, "token collision")
	}
	if lastUsed.Valid {
		t := lastUsed.Time
		tok.LastUsedAt = &t
	}
	return tok, nil
}

func (s *Store) RevokeAPIToken(ctx context.Context, id int64) (domain.APIToken, error) {
	var (
		tok      domain.APIToken
		lastUsed sql.NullTime
	)
	err := s.queryRowContext(
		ctx,
		`UPDATE api_tokens
SET is_active = FALSE
WHERE id = ?
RETURNING id, name, token_prefix, last_used_at, is_active, created_at`,
		id,
	).Scan(&tok.ID, &tok.Name, &tok.TokenPrefix, &lastUsed, &tok.IsActive, &tok.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.APIToken{}, fmt.Errorf("%w: token %d not found", domain.ErrNotFound, id)
		}
		return domain.APIToken{}, err
	}
	if lastUsed.Valid {
		t := lastUsed.Time
		tok.LastUsedAt = &t
	}
	return tok, nil
}

func (s *Store) DeleteAPIToken(ctx context.Context, id int64) (domain.APIToken, error) {
	var (
		tok      domain.APIToken
		lastUsed sql.NullTime
	)
	err := s.queryRowContext(
		ctx,
		`DELETE FROM api_tokens
WHERE id = ?
RETURNING id, name, token_prefix, last_used_at, is_active, created_at`,
		id,
	).Scan(&tok.ID, &tok.Name, &tok.TokenPrefix, &lastUsed, &tok.IsActive, &tok.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.APIToken{}, fmt.Errorf("%w: token %d not found", domain.ErrNotFound, id)
		}
		return domain.APIToken{}, err
	}
	if lastUsed.Valid {
		t := lastUsed.Time
		tok.LastUsedAt = &t
	}
	return tok, nil
}

// VerifyAndTouchAPITokenHash returns the active token metadata, or a zero ID for no match.
func (s *Store) VerifyAndTouchAPITokenHash(ctx context.Context, tokenHash string) (domain.VerifiedAPIToken, error) {
	var tok domain.VerifiedAPIToken
	err := s.queryRowContext(
		ctx,
		`UPDATE api_tokens
SET last_used_at = NOW()
WHERE token_hash = ? AND is_active = TRUE
RETURNING id, name, token_prefix`,
		tokenHash,
	).Scan(&tok.ID, &tok.Name, &tok.TokenPrefix)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.VerifiedAPIToken{}, nil
		}
		return domain.VerifiedAPIToken{}, err
	}
	return tok, nil
}
