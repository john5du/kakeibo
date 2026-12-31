package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"kakeibo/backend/internal/domain"
)

// --- Channels ---

const uniqueOfframpChannelAccountConstraint = "uq_offramp_channels_account_id"

func mapOfframpChannelPGError(err error, defaultConflictMsg string) error {
	if isPGUniqueConstraint(err, uniqueOfframpChannelAccountConstraint) {
		return fmt.Errorf("%w: 该记账账户已绑定其他渠道，一个记账账户只能绑定一个渠道", domain.ErrConflict)
	}
	return mapPGError(err, defaultConflictMsg)
}

const offrampChannelSelect = `SELECT
  c.id, c.code, c.name, c.usage_scope, c.currency, c.sync_currencies,
  c.account_id, COALESCE(a.name, ''), c.sort_order, c.is_active, c.created_at
FROM offramp_channels c
LEFT JOIN accounts a ON a.id = c.account_id`

func scanOfframpChannel(row rowScanner) (domain.OfframpChannel, error) {
	var (
		item      domain.OfframpChannel
		scope     string
		accountID sql.NullInt64
	)
	if err := row.Scan(
		&item.ID, &item.Code, &item.Name, &scope, &item.Currency, &item.SyncCurrencies,
		&accountID, &item.AccountName, &item.SortOrder, &item.IsActive, &item.CreatedAt,
	); err != nil {
		return item, err
	}
	item.UsageScope = domain.OfframpUsageScope(scope)
	if accountID.Valid {
		v := accountID.Int64
		item.AccountID = &v
	}
	return item, nil
}

func listOfframpChannelsQ(ctx context.Context, q querier) ([]domain.OfframpChannel, error) {
	rows, err := queryRows(ctx, q, offrampChannelSelect+` ORDER BY c.sort_order ASC, c.id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list offramp channels: %w", err)
	}
	defer rows.Close()
	items := []domain.OfframpChannel{}
	for rows.Next() {
		item, err := scanOfframpChannel(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetOfframpChannelByID(ctx context.Context, id int64) (domain.OfframpChannel, error) {
	item, err := scanOfframpChannel(s.queryRowContext(ctx, offrampChannelSelect+` WHERE c.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return item, fmt.Errorf("%w: 渠道不存在", domain.ErrNotFound)
	}
	return item, err
}

func (s *Store) GetOfframpChannelByCode(ctx context.Context, code string) (domain.OfframpChannel, error) {
	item, err := scanOfframpChannel(s.queryRowContext(ctx, offrampChannelSelect+` WHERE c.code = ?`, code))
	if errors.Is(err, sql.ErrNoRows) {
		return item, fmt.Errorf("%w: 渠道不存在", domain.ErrNotFound)
	}
	return item, err
}

func (s *Store) GetOfframpChannelByAccountID(ctx context.Context, accountID int64) (domain.OfframpChannel, error) {
	item, err := scanOfframpChannel(s.queryRowContext(ctx, offrampChannelSelect+` WHERE c.account_id = ?`, accountID))
	if errors.Is(err, sql.ErrNoRows) {
		return item, fmt.Errorf("%w: 渠道不存在", domain.ErrNotFound)
	}
	return item, err
}

type OfframpChannelInput struct {
	Code           string
	Name           string
	UsageScope     domain.OfframpUsageScope
	Currency       string
	SyncCurrencies string
	AccountID      *int64
	SortOrder      int
	IsActive       bool
}

func (s *Store) CreateOfframpChannel(ctx context.Context, in OfframpChannelInput) (domain.OfframpChannel, error) {
	var id int64
	err := s.queryRowContext(
		ctx,
		`INSERT INTO offramp_channels (code, name, usage_scope, currency, sync_currencies, account_id, sort_order, is_active)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id`,
		in.Code, in.Name, string(in.UsageScope), in.Currency, in.SyncCurrencies, nullableInt64Arg(in.AccountID), in.SortOrder, in.IsActive,
	).Scan(&id)
	if err != nil {
		return domain.OfframpChannel{}, mapOfframpChannelPGError(err, "渠道标识已存在")
	}
	return s.GetOfframpChannelByID(ctx, id)
}

func (s *Store) UpdateOfframpChannel(ctx context.Context, id int64, in OfframpChannelInput) (domain.OfframpChannel, error) {
	var updated domain.OfframpChannel
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var oldCode, oldScope string
		if err := tx.QueryRowContext(
			ctx,
			`SELECT code, usage_scope FROM offramp_channels WHERE id = $1 FOR UPDATE`,
			id,
		).Scan(&oldCode, &oldScope); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: 渠道不存在", domain.ErrNotFound)
			}
			return err
		}

		if string(in.UsageScope) != oldScope {
			refCount, err := countChannelReferencesTx(ctx, tx, oldCode)
			if err != nil {
				return err
			}
			if refCount > 0 {
				return fmt.Errorf("%w: 该渠道已有 %d 条历史消费或核对记录，无法修改归属池类型", domain.ErrConflict, refCount)
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE offramp_channels
SET code = $1, name = $2, usage_scope = $3, currency = $4, sync_currencies = $5,
    account_id = $6, sort_order = $7, is_active = $8
WHERE id = $9`,
			in.Code, in.Name, string(in.UsageScope), in.Currency, in.SyncCurrencies,
			nullableInt64Arg(in.AccountID), in.SortOrder, in.IsActive, id,
		); err != nil {
			return mapOfframpChannelPGError(err, "渠道标识冲突或关联账户无效")
		}

		if in.Code != oldCode {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_hkd_usages SET channel_code = $1, updated_at = NOW() WHERE channel_code = $2`,
				in.Code, oldCode,
			); err != nil {
				return err
			}
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_usdt_usages SET channel_code = $1, updated_at = NOW() WHERE channel_code = $2`,
				in.Code, oldCode,
			); err != nil {
				return err
			}
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_cashback_reconciliations SET channel_code = $1, updated_at = NOW() WHERE channel_code = $2`,
				in.Code, oldCode,
			); err != nil {
				return err
			}
		}

		var err error
		updated, err = scanOfframpChannel(tx.QueryRowContext(ctx, offrampChannelSelect+` WHERE c.id = $1`, id))
		return err
	})
	return updated, err
}

func (s *Store) DeleteOfframpChannel(ctx context.Context, id int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var code string
		if err := tx.QueryRowContext(
			ctx,
			`SELECT code FROM offramp_channels WHERE id = $1 FOR UPDATE`,
			id,
		).Scan(&code); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: 渠道不存在", domain.ErrNotFound)
			}
			return err
		}

		refCount, err := countChannelReferencesTx(ctx, tx, code)
		if err != nil {
			return err
		}
		if refCount > 0 {
			return fmt.Errorf("%w: 该渠道已被 %d 条历史消费或核对记录引用，无法删除", domain.ErrConflict, refCount)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM offramp_channels WHERE id = $1`, id); err != nil {
			return mapPGError(err, "无法删除已关联数据的渠道")
		}
		return nil
	})
}

func countChannelReferencesTx(ctx context.Context, tx *sql.Tx, channelCode string) (int, error) {
	var total int
	err := tx.QueryRowContext(
		ctx,
		`SELECT
  (SELECT COUNT(1) FROM offramp_hkd_usages WHERE channel_code = $1) +
  (SELECT COUNT(1) FROM offramp_usdt_usages WHERE channel_code = $1) +
  (SELECT COUNT(1) FROM offramp_cashback_reconciliations WHERE channel_code = $1)`,
		channelCode,
	).Scan(&total)
	return total, err
}

// --- Cashback Rules ---

func listOfframpCashbackRulesQ(ctx context.Context, q querier) ([]domain.OfframpCashbackRule, error) {
	return listOfframpCashbackRulesByChannelQ(ctx, q, "")
}

func (s *Store) ListOfframpCashbackRulesByChannel(ctx context.Context, channelCode string) ([]domain.OfframpCashbackRule, error) {
	return listOfframpCashbackRulesByChannelQ(ctx, s.db, channelCode)
}

func listOfframpCashbackRulesByChannelQ(ctx context.Context, q querier, channelCode string) ([]domain.OfframpCashbackRule, error) {
	query := `SELECT id, channel_code, to_char(effective_date, 'YYYY-MM-DD'), rate::text, note, created_at
FROM offramp_cashback_rules`
	var args []any
	if channelCode != "" {
		query += ` WHERE channel_code = ?`
		args = append(args, channelCode)
	}
	query += ` ORDER BY channel_code ASC, effective_date ASC, id ASC`
	rows, err := queryRows(ctx, q, query, args...)
	if err != nil {
		if channelCode != "" {
			return nil, fmt.Errorf("list cashback rules for channel %s: %w", channelCode, err)
		}
		return nil, fmt.Errorf("list cashback rules: %w", err)
	}
	defer rows.Close()
	items := []domain.OfframpCashbackRule{}
	for rows.Next() {
		var r domain.OfframpCashbackRule
		if err := rows.Scan(&r.ID, &r.ChannelCode, &r.EffectiveDate, &r.Rate, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

type OfframpCashbackRuleInput struct {
	ChannelCode   string
	EffectiveDate string
	Rate          string
	Note          string
}

func (s *Store) CreateOfframpCashbackRule(ctx context.Context, in OfframpCashbackRuleInput) (domain.OfframpCashbackRule, error) {
	var out domain.OfframpCashbackRule
	err := s.queryRowContext(
		ctx,
		`INSERT INTO offramp_cashback_rules (channel_code, effective_date, rate, note)
VALUES (?, ?::date, ?, ?)
RETURNING id, channel_code, to_char(effective_date, 'YYYY-MM-DD'), rate::text, note, created_at`,
		in.ChannelCode, in.EffectiveDate, in.Rate, in.Note,
	).Scan(&out.ID, &out.ChannelCode, &out.EffectiveDate, &out.Rate, &out.Note, &out.CreatedAt)
	if err != nil {
		return out, mapPGError(err, "该渠道在同一生效日期已存在返现规则")
	}
	return out, nil
}

func (s *Store) UpdateOfframpCashbackRule(ctx context.Context, id int64, in OfframpCashbackRuleInput) (domain.OfframpCashbackRule, error) {
	var out domain.OfframpCashbackRule
	err := s.queryRowContext(
		ctx,
		`UPDATE offramp_cashback_rules
SET channel_code = ?, effective_date = ?::date, rate = ?, note = ?
WHERE id = ?
RETURNING id, channel_code, to_char(effective_date, 'YYYY-MM-DD'), rate::text, note, created_at`,
		in.ChannelCode, in.EffectiveDate, in.Rate, in.Note, id,
	).Scan(&out.ID, &out.ChannelCode, &out.EffectiveDate, &out.Rate, &out.Note, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: 返现规则不存在", domain.ErrNotFound)
	}
	if err != nil {
		return out, mapPGError(err, "该渠道在同一生效日期已存在返现规则")
	}
	return out, nil
}

func (s *Store) DeleteOfframpCashbackRule(ctx context.Context, id int64) error {
	res, err := s.execContext(ctx, `DELETE FROM offramp_cashback_rules WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 返现规则不存在", domain.ErrNotFound)
	}
	return nil
}

// --- Cost Periods ---

func scanOfframpCostPeriod(row rowScanner) (domain.OfframpCostPeriod, error) {
	var (
		p      domain.OfframpCostPeriod
		manual sql.NullString
	)
	if err := row.Scan(
		&p.ID, &p.PeriodCode, &p.InvestedCNY, &p.PurchasedUSDT, &manual, &p.Note, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return p, err
	}
	if manual.Valid {
		v := manual.String
		p.ManualOutCost = &v
	}
	return p, nil
}

const offrampCostPeriodCols = `id, period_code, invested_cny::text, purchased_usdt::text, manual_out_cost::text, note, created_at, updated_at`

func listOfframpCostPeriodsQ(ctx context.Context, q querier) ([]domain.OfframpCostPeriod, error) {
	rows, err := queryRows(ctx, q, `SELECT `+offrampCostPeriodCols+` FROM offramp_cost_periods ORDER BY period_code ASC`)
	if err != nil {
		return nil, fmt.Errorf("list cost periods: %w", err)
	}
	defer rows.Close()
	items := []domain.OfframpCostPeriod{}
	for rows.Next() {
		item, err := scanOfframpCostPeriod(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type OfframpCostPeriodInput struct {
	PeriodCode    string
	InvestedCNY   string
	PurchasedUSDT string
	ManualOutCost *string
	Note          string
}

func (s *Store) CreateOfframpCostPeriod(ctx context.Context, in OfframpCostPeriodInput) (domain.OfframpCostPeriod, error) {
	out, err := scanOfframpCostPeriod(s.queryRowContext(
		ctx,
		`INSERT INTO offramp_cost_periods (period_code, invested_cny, purchased_usdt, manual_out_cost, note)
VALUES (?, ?, ?, ?, ?)
RETURNING `+offrampCostPeriodCols,
		in.PeriodCode, in.InvestedCNY, in.PurchasedUSDT, nullableStringArg(in.ManualOutCost), in.Note,
	))
	if err != nil {
		return out, mapPGError(err, "该成本期次已存在")
	}
	return out, nil
}

func (s *Store) UpdateOfframpCostPeriod(ctx context.Context, id int64, in OfframpCostPeriodInput) (domain.OfframpCostPeriod, error) {
	var out domain.OfframpCostPeriod
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var oldCode string
		if err := tx.QueryRowContext(
			ctx,
			`SELECT period_code FROM offramp_cost_periods WHERE id = $1 FOR UPDATE`,
			id,
		).Scan(&oldCode); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: 成本期次不存在", domain.ErrNotFound)
			}
			return err
		}
		var err error
		out, err = scanOfframpCostPeriod(tx.QueryRowContext(
			ctx,
			`UPDATE offramp_cost_periods
SET period_code = $1, invested_cny = $2, purchased_usdt = $3, manual_out_cost = $4, note = $5, updated_at = NOW()
WHERE id = $6
RETURNING `+offrampCostPeriodCols,
			in.PeriodCode, in.InvestedCNY, in.PurchasedUSDT, nullableStringArg(in.ManualOutCost), in.Note, id,
		))
		if err != nil {
			return mapPGError(err, "成本期次重复")
		}
		if in.PeriodCode != oldCode {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_batches SET cost_period_code = $1, updated_at = NOW() WHERE cost_period_code = $2`,
				in.PeriodCode, oldCode,
			); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (s *Store) DeleteOfframpCostPeriod(ctx context.Context, id int64) (domain.OfframpCostPeriod, error) {
	out, err := scanOfframpCostPeriod(s.queryRowContext(
		ctx,
		`DELETE FROM offramp_cost_periods WHERE id = ? RETURNING `+offrampCostPeriodCols,
		id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: 成本期次不存在", domain.ErrNotFound)
	}
	return out, err
}

// --- Batches ---

const offrampBatchCols = `id, batch_code, to_char(withdrawal_date, 'YYYY-MM-DD'), route_source, route_type, record_status,
  platform, start_usdt::text, cost_period_code, kraken_currency,
  kraken_gross_amount::text, kraken_trade_fee::text, kraken_withdraw_fee::text,
  wise_deposit_amount::text, wise_arrival_amount::text, wise_fee::text,
  to_char(effective_pool_date, 'YYYY-MM-DD'), note, created_at, updated_at`

func scanOfframpBatch(row rowScanner) (domain.OfframpBatch, error) {
	var (
		b                                                        domain.OfframpBatch
		routeType, recordStatus                                  string
		kGross, kTrade, kWithdraw, wDep, wArr, wFee, effPoolDate sql.NullString
	)
	if err := row.Scan(
		&b.ID, &b.BatchCode, &b.WithdrawalDate, &b.RouteSource, &routeType, &recordStatus,
		&b.Platform, &b.StartUSDT, &b.CostPeriodCode, &b.KrakenCurrency,
		&kGross, &kTrade, &kWithdraw, &wDep, &wArr, &wFee, &effPoolDate,
		&b.Note, &b.CreatedAt, &b.UpdatedAt,
	); err != nil {
		return b, err
	}
	b.RouteType = domain.OfframpRouteType(routeType)
	b.RecordStatus = domain.OfframpRecordStatus(recordStatus)
	b.KrakenGrossAmount = nullStrPtr(kGross)
	b.KrakenTradeFee = nullStrPtr(kTrade)
	b.KrakenWithdrawFee = nullStrPtr(kWithdraw)
	b.WiseDepositAmount = nullStrPtr(wDep)
	b.WiseArrivalAmount = nullStrPtr(wArr)
	b.WiseFee = nullStrPtr(wFee)
	b.EffectivePoolDate = nullStrPtr(effPoolDate)
	return b, nil
}

func listOfframpBatchesQ(ctx context.Context, q querier) ([]domain.OfframpBatch, error) {
	rows, err := queryRows(ctx, q, `SELECT `+offrampBatchCols+` FROM offramp_batches ORDER BY withdrawal_date ASC, batch_code ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list offramp batches: %w", err)
	}
	defer rows.Close()
	items := []domain.OfframpBatch{}
	for rows.Next() {
		item, err := scanOfframpBatch(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetOfframpBatchByID(ctx context.Context, id int64) (domain.OfframpBatch, error) {
	out, err := scanOfframpBatch(s.queryRowContext(ctx, `SELECT `+offrampBatchCols+` FROM offramp_batches WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: 出金批次不存在", domain.ErrNotFound)
	}
	return out, err
}

type OfframpBatchInput struct {
	BatchCode         string
	WithdrawalDate    string
	RouteSource       string
	RouteType         domain.OfframpRouteType
	RecordStatus      domain.OfframpRecordStatus
	Platform          string
	StartUSDT         string
	CostPeriodCode    string
	KrakenCurrency    string
	KrakenGrossAmount *string
	KrakenTradeFee    *string
	KrakenWithdrawFee *string
	WiseDepositAmount *string
	WiseArrivalAmount *string
	WiseFee           *string
	EffectivePoolDate *string
	Note              string
}

func (s *Store) CreateOfframpBatch(ctx context.Context, in OfframpBatchInput) (domain.OfframpBatch, error) {
	out, err := scanOfframpBatch(s.queryRowContext(
		ctx,
		`INSERT INTO offramp_batches (
  batch_code, withdrawal_date, route_source, route_type, record_status,
  platform, start_usdt, cost_period_code, kraken_currency,
  kraken_gross_amount, kraken_trade_fee, kraken_withdraw_fee,
  wise_deposit_amount, wise_arrival_amount, wise_fee, effective_pool_date, note
) VALUES (?, ?::date, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::date, ?)
RETURNING `+offrampBatchCols,
		in.BatchCode, in.WithdrawalDate, in.RouteSource, string(in.RouteType), string(in.RecordStatus),
		in.Platform, in.StartUSDT, in.CostPeriodCode, in.KrakenCurrency,
		nullableStringArg(in.KrakenGrossAmount), nullableStringArg(in.KrakenTradeFee), nullableStringArg(in.KrakenWithdrawFee),
		nullableStringArg(in.WiseDepositAmount), nullableStringArg(in.WiseArrivalAmount), nullableStringArg(in.WiseFee),
		nullableStringArg(in.EffectivePoolDate), in.Note,
	))
	if err != nil {
		return out, mapPGError(err, "出金批次号已存在")
	}
	return out, nil
}

func (s *Store) UpdateOfframpBatch(ctx context.Context, id int64, in OfframpBatchInput) (domain.OfframpBatch, error) {
	var out domain.OfframpBatch
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var oldCode string
		if err := tx.QueryRowContext(
			ctx,
			`SELECT batch_code FROM offramp_batches WHERE id = $1 FOR UPDATE`,
			id,
		).Scan(&oldCode); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: 出金批次不存在", domain.ErrNotFound)
			}
			return err
		}
		var err error
		out, err = scanOfframpBatch(tx.QueryRowContext(
			ctx,
			`UPDATE offramp_batches
SET batch_code = $1, withdrawal_date = $2::date, route_source = $3, route_type = $4, record_status = $5,
    platform = $6, start_usdt = $7, cost_period_code = $8, kraken_currency = $9,
    kraken_gross_amount = $10, kraken_trade_fee = $11, kraken_withdraw_fee = $12,
    wise_deposit_amount = $13, wise_arrival_amount = $14, wise_fee = $15,
    effective_pool_date = $16::date, note = $17, updated_at = NOW()
WHERE id = $18
RETURNING `+offrampBatchCols,
			in.BatchCode, in.WithdrawalDate, in.RouteSource, string(in.RouteType), string(in.RecordStatus),
			in.Platform, in.StartUSDT, in.CostPeriodCode, in.KrakenCurrency,
			nullableStringArg(in.KrakenGrossAmount), nullableStringArg(in.KrakenTradeFee), nullableStringArg(in.KrakenWithdrawFee),
			nullableStringArg(in.WiseDepositAmount), nullableStringArg(in.WiseArrivalAmount), nullableStringArg(in.WiseFee),
			nullableStringArg(in.EffectivePoolDate), in.Note, id,
		))
		if err != nil {
			return mapPGError(err, "出金批次号冲突")
		}
		if in.BatchCode != oldCode {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_hkd_usages SET pinned_batch_code = $1, updated_at = NOW() WHERE pinned_batch_code = $2`,
				in.BatchCode, oldCode,
			); err != nil {
				return err
			}
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_hkd_pinned_splits SET batch_code = $1 WHERE batch_code = $2`,
				in.BatchCode, oldCode,
			); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (s *Store) DeleteOfframpBatch(ctx context.Context, id int64) (domain.OfframpBatch, error) {
	out, err := scanOfframpBatch(s.queryRowContext(
		ctx,
		`DELETE FROM offramp_batches WHERE id = ? RETURNING `+offrampBatchCols,
		id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: 出金批次不存在", domain.ErrNotFound)
	}
	return out, err
}
