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
	return getSettingsQ(ctx, s.db, loc)
}

func getSettingsQ(ctx context.Context, q querier, loc *time.Location) (domain.LedgerSettings, error) {
	if loc == nil {
		loc = time.UTC
	}
	var (
		out      domain.LedgerSettings
		earliest sql.NullTime
	)
	err := queryRow(
		ctx,
		q,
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
	).Scan(&out.ID, &out.BookName, &out.BaseCurrency, &out.DefaultTripCategoryID, &out.UpdatedAt, &earliest)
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
	return out, nil
}

func (s *Store) GetLedgerOverview(ctx context.Context, loc *time.Location, now time.Time) (domain.LedgerOverview, error) {
	return readSnapshot(ctx, s, func(q querier) (domain.LedgerOverview, error) {
		return getLedgerOverview(ctx, q, loc, now)
	})
}

func getLedgerOverview(ctx context.Context, q querier, loc *time.Location, now time.Time) (domain.LedgerOverview, error) {
	if loc == nil {
		loc = time.UTC
	}
	settings, err := getSettingsQ(ctx, q, loc)
	if err != nil {
		return domain.LedgerOverview{}, err
	}
	// Probe the occurred_at index for each candidate year. Converting every
	// transaction to local time on every page load would scan the whole ledger.
	rows, err := q.QueryContext(ctx, `
SELECT y
FROM generate_series(
  EXTRACT(YEAR FROM (SELECT MIN(occurred_at) FROM transactions) AT TIME ZONE $1)::int,
  EXTRACT(YEAR FROM (SELECT MAX(occurred_at) FROM transactions) AT TIME ZONE $1)::int
) AS years(y)
WHERE EXISTS (
  SELECT FROM transactions
  WHERE occurred_at >= make_timestamptz(y, 1, 1, 0, 0, 0, $1)
    AND occurred_at < make_timestamptz(y + 1, 1, 1, 0, 0, 0, $1)
)
UNION SELECT $2::int
ORDER BY y DESC`, loc.String(), now.In(loc).Year())
	if err != nil {
		return domain.LedgerOverview{}, err
	}
	defer rows.Close()
	overview := domain.LedgerOverview{LedgerSettings: settings}
	for rows.Next() {
		var year int
		if err := rows.Scan(&year); err != nil {
			return domain.LedgerOverview{}, err
		}
		overview.AvailableYears = append(overview.AvailableYears, year)
	}
	return overview, rows.Err()
}

type UpdateSettingsInput struct {
	BookName              string
	BaseCurrency          string
	DefaultTripCategoryID *int64
}

func (s *Store) UpdateSettings(ctx context.Context, in UpdateSettingsInput, loc *time.Location) (domain.LedgerSettings, error) {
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
		in.DefaultTripCategoryID,
	)
	if err != nil {
		return domain.LedgerSettings{}, mapPGError(err, "invalid default trip category")
	}
	return s.GetSettings(ctx, loc)
}

const categoryColumns = `id, direction, name, emoji, color, sort_order, is_active, created_at`

func scanCategory(row rowScanner) (domain.Category, error) {
	var c domain.Category
	err := row.Scan(&c.ID, &c.Direction, &c.Name, &c.Emoji, &c.Color, &c.SortOrder, &c.IsActive, &c.CreatedAt)
	return c, err
}

// ListCategories returns categories ordered by direction, sort_order, and id.
func (s *Store) ListCategories(ctx context.Context, direction string, includeInactive bool) ([]domain.Category, error) {
	return listCategories(ctx, s.db, direction, includeInactive)
}

func listCategories(ctx context.Context, q querier, direction string, includeInactive bool) ([]domain.Category, error) {
	query := `SELECT ` + categoryColumns + `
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

	rows, err := queryRows(ctx, q, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Category, 0, 16)
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (s *Store) GetCategoryByID(ctx context.Context, id int64) (domain.Category, error) {
	c, err := scanCategory(s.queryRowContext(
		ctx,
		`SELECT `+categoryColumns+`
FROM categories
WHERE id = ?`,
		id,
	))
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

	c, err := scanCategory(s.queryRowContext(
		ctx,
		`INSERT INTO categories (direction, name, emoji, color, sort_order, is_active)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING `+categoryColumns,
		string(in.Direction),
		in.Name,
		in.Emoji,
		in.Color,
		sortOrder,
		in.IsActive,
	))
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
		var err error
		c, err = scanCategory(tx.QueryRowContext(
			ctx,
			rebind(`UPDATE categories
SET name = ?, emoji = ?, color = ?, sort_order = ?, is_active = ?
WHERE id = ?
RETURNING `+categoryColumns),
			in.Name,
			in.Emoji,
			in.Color,
			in.SortOrder,
			in.IsActive,
			id,
		))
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

const accountColumns = `id, name, default_currency, fee_enabled, fee_rate::numeric(8, 6)::text, fee_threshold_cny::numeric(12, 2)::text, sort_order, is_active, created_at`

func scanAccount(row rowScanner) (domain.Account, error) {
	var a domain.Account
	err := row.Scan(
		&a.ID,
		&a.Name,
		&a.DefaultCurrency,
		&a.FeeEnabled,
		&a.FeeRate,
		&a.FeeThresholdCNY,
		&a.SortOrder,
		&a.IsActive,
		&a.CreatedAt,
	)
	return a, err
}

// ListAccounts returns accounts ordered by sort_order and id.
func (s *Store) ListAccounts(ctx context.Context, includeInactive bool) ([]domain.Account, error) {
	return listAccounts(ctx, s.db, includeInactive)
}

func listAccounts(ctx context.Context, q querier, includeInactive bool) ([]domain.Account, error) {
	query := `SELECT ` + accountColumns + `
FROM accounts`
	if !includeInactive {
		query += ` WHERE is_active = TRUE`
	}
	query += ` ORDER BY sort_order ASC, id ASC`

	rows, err := queryRows(ctx, q, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Account, 0, 8)
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (s *Store) GetAccountByID(ctx context.Context, id int64) (domain.Account, error) {
	a, err := scanAccount(s.queryRowContext(
		ctx,
		`SELECT `+accountColumns+`
FROM accounts
WHERE id = ?`,
		id,
	))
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
	FeeEnabled      bool
	FeeRate         string
	FeeThresholdCNY string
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

	feeRate := in.FeeRate
	if feeRate == "" {
		feeRate = "0.000000"
	}
	feeThreshold := defaultZeroCNY(in.FeeThresholdCNY)

	a, err := scanAccount(s.queryRowContext(
		ctx,
		`INSERT INTO accounts (name, default_currency, fee_enabled, fee_rate, fee_threshold_cny, sort_order, is_active)
VALUES (?, ?, ?, ?::numeric(8, 6), ?::numeric(12, 2), ?, ?)
RETURNING `+accountColumns,
		in.Name,
		in.DefaultCurrency,
		in.FeeEnabled,
		feeRate,
		feeThreshold,
		sortOrder,
		in.IsActive,
	))
	if err != nil {
		return domain.Account{}, mapPGError(err, "account name already exists")
	}
	return a, nil
}

type UpdateAccountInput struct {
	Name            string
	DefaultCurrency string
	FeeEnabled      bool
	FeeRate         string
	FeeThresholdCNY string
	SortOrder       int
	IsActive        bool
}

func (s *Store) UpdateAccount(ctx context.Context, id int64, in UpdateAccountInput) (domain.Account, error) {
	feeRate := in.FeeRate
	if feeRate == "" {
		feeRate = "0.000000"
	}
	feeThreshold := defaultZeroCNY(in.FeeThresholdCNY)

	var a domain.Account
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		a, err = scanAccount(tx.QueryRowContext(
			ctx,
			rebind(`UPDATE accounts
SET name = ?, default_currency = ?, fee_enabled = ?, fee_rate = ?::numeric(8, 6), fee_threshold_cny = ?::numeric(12, 2), sort_order = ?, is_active = ?
WHERE id = ?
RETURNING `+accountColumns),
			in.Name,
			in.DefaultCurrency,
			in.FeeEnabled,
			feeRate,
			feeThreshold,
			in.SortOrder,
			in.IsActive,
			id,
		))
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

const apiTokenColumns = `id, name, token_prefix, last_used_at, is_active, created_at`

func scanAPIToken(row rowScanner) (domain.APIToken, error) {
	var tok domain.APIToken
	err := row.Scan(&tok.ID, &tok.Name, &tok.TokenPrefix, &tok.LastUsedAt, &tok.IsActive, &tok.CreatedAt)
	return tok, err
}

func (s *Store) ListAPITokens(ctx context.Context) ([]domain.APIToken, error) {
	rows, err := s.queryContext(ctx, `SELECT `+apiTokenColumns+`
FROM api_tokens
ORDER BY is_active DESC, created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.APIToken, 0, 8)
	for rows.Next() {
		tok, err := scanAPIToken(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, tok)
	}
	return items, rows.Err()
}

func (s *Store) CreateAPIToken(ctx context.Context, name string, tokenPrefix string, tokenHash string) (domain.APIToken, error) {
	tok, err := scanAPIToken(s.queryRowContext(ctx, `INSERT INTO api_tokens (name, token_prefix, token_hash, is_active)
VALUES (?, ?, ?, TRUE)
RETURNING `+apiTokenColumns, name, tokenPrefix, tokenHash))
	if err != nil {
		return domain.APIToken{}, mapPGError(err, "token collision")
	}
	return tok, nil
}

func (s *Store) RevokeAPIToken(ctx context.Context, id int64) (domain.APIToken, error) {
	return s.changeAPIToken(ctx, `UPDATE api_tokens SET is_active = FALSE WHERE id = ?`, id)
}

func (s *Store) DeleteAPIToken(ctx context.Context, id int64) (domain.APIToken, error) {
	return s.changeAPIToken(ctx, `DELETE FROM api_tokens WHERE id = ?`, id)
}

func (s *Store) changeAPIToken(ctx context.Context, query string, id int64) (domain.APIToken, error) {
	tok, err := scanAPIToken(s.queryRowContext(ctx, query+" RETURNING "+apiTokenColumns, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.APIToken{}, fmt.Errorf("%w: token %d not found", domain.ErrNotFound, id)
	}
	return tok, err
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
