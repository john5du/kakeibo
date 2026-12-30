package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
)

var errOfframpDryRun = errors.New("offramp dry run rollback")

// --- Raw Workspace Loader ---

func (s *Store) LoadOfframpRawData(ctx context.Context) (domain.OfframpRawData, error) {
	return loadOfframpRawData(ctx, s.db)
}

func loadOfframpRawData(ctx context.Context, q querier) (domain.OfframpRawData, error) {
	var data domain.OfframpRawData

	// 1. Settings
	var settings domain.OfframpSettings
	err := q.QueryRowContext(
		ctx,
		`SELECT id, monthly_fx_loss_allowance_cny::text, updated_at FROM offramp_settings WHERE id = 1`,
	).Scan(&settings.ID, &settings.MonthlyFXLossAllowanceCNY, &settings.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		settings = domain.OfframpSettings{
			ID:                        1,
			MonthlyFXLossAllowanceCNY: "200.00",
			UpdatedAt:                 time.Now().UTC(),
		}
	} else if err != nil {
		return data, fmt.Errorf("load offramp settings: %w", err)
	}
	data.Settings = settings

	// 2. Channels
	channels, err := listOfframpChannelsQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.Channels = channels

	// 3. Cashback rules
	rules, err := listOfframpCashbackRulesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.CashbackRules = rules

	// 4. Cost periods
	periods, err := listOfframpCostPeriodsQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.CostPeriods = periods

	// 5. Batches
	batches, err := listOfframpBatchesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.Batches = batches

	// 6. HKD usages + pinned splits
	hkdUsages, err := listOfframpHKDUsagesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.HKDUsages = hkdUsages

	// 7. USDT usages
	usdtUsages, err := listOfframpUSDTUsagesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.USDTUsages = usdtUsages

	// 8. Cashback reconciliations
	recons, err := listOfframpReconciliationsQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.Reconciliations = recons

	return data, nil
}

// --- Settings ---

func (s *Store) UpdateOfframpSettings(ctx context.Context, monthlyAllowanceCNY string) (domain.OfframpSettings, error) {
	var out domain.OfframpSettings
	err := s.queryRowContext(
		ctx,
		`INSERT INTO offramp_settings (id, monthly_fx_loss_allowance_cny, updated_at)
VALUES (1, ?, NOW())
ON CONFLICT (id) DO UPDATE
  SET monthly_fx_loss_allowance_cny = EXCLUDED.monthly_fx_loss_allowance_cny,
      updated_at = NOW()
RETURNING id, monthly_fx_loss_allowance_cny::text, updated_at`,
		monthlyAllowanceCNY,
	).Scan(&out.ID, &out.MonthlyFXLossAllowanceCNY, &out.UpdatedAt)
	if err != nil {
		return out, mapPGError(err, "更新出金参数失败")
	}
	return out, nil
}

// --- Channels ---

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

func (s *Store) ListOfframpChannels(ctx context.Context) ([]domain.OfframpChannel, error) {
	return listOfframpChannelsQ(ctx, s.db)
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
		return domain.OfframpChannel{}, mapPGError(err, "渠道标识已存在")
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
			return mapPGError(err, "渠道标识冲突或关联账户无效")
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

func (s *Store) ListOfframpCashbackRules(ctx context.Context) ([]domain.OfframpCashbackRule, error) {
	return listOfframpCashbackRulesQ(ctx, s.db)
}

func listOfframpCashbackRulesQ(ctx context.Context, q querier) ([]domain.OfframpCashbackRule, error) {
	rows, err := queryRows(
		ctx,
		q,
		`SELECT id, channel_code, to_char(effective_date, 'YYYY-MM-DD'), rate::text, note, created_at
FROM offramp_cashback_rules
ORDER BY channel_code ASC, effective_date ASC, id ASC`,
	)
	if err != nil {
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

func (s *Store) ListOfframpCashbackRulesByChannel(ctx context.Context, channelCode string) ([]domain.OfframpCashbackRule, error) {
	rows, err := s.queryContext(
		ctx,
		`SELECT id, channel_code, to_char(effective_date, 'YYYY-MM-DD'), rate::text, note, created_at
FROM offramp_cashback_rules
WHERE channel_code = ?
ORDER BY effective_date ASC, id ASC`,
		channelCode,
	)
	if err != nil {
		return nil, fmt.Errorf("list cashback rules for channel %s: %w", channelCode, err)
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

func (s *Store) ListOfframpCostPeriods(ctx context.Context) ([]domain.OfframpCostPeriod, error) {
	return listOfframpCostPeriodsQ(ctx, s.db)
}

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
		b                                                                           domain.OfframpBatch
		routeType, recordStatus                                                     string
		kGross, kTrade, kWithdraw, wDep, wArr, wFee, effPoolDate                    sql.NullString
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

func (s *Store) ListOfframpBatches(ctx context.Context) ([]domain.OfframpBatch, error) {
	return listOfframpBatchesQ(ctx, s.db)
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

// --- HKD Usages ---

const offrampHKDUsageCols = `id, seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd::text, spend_cny::text, fx_received_cny::text, locked_cashback_rate::text,
  pinned_batch_code, ledger_tx_count, ledger_synced_at, import_source, import_key, note, audit_note, created_at, updated_at`

func scanOfframpHKDUsage(row rowScanner) (domain.OfframpHKDUsage, error) {
	var (
		u                                    domain.OfframpHKDUsage
		entryMode, usageType                 string
		usedHKD, spendCNY, fxCNY, lockedRate sql.NullString
		txCount                              sql.NullInt64
		syncedAt                             sql.NullTime
		importKey                            sql.NullString
	)
	if err := row.Scan(
		&u.ID, &u.SeqNo, &entryMode, &u.PeriodInput, &usageType, &u.ChannelCode,
		&usedHKD, &spendCNY, &fxCNY, &lockedRate,
		&u.PinnedBatchCode, &txCount, &syncedAt, &u.ImportSource, &importKey, &u.Note, &u.AuditNote, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return u, err
	}
	u.EntryMode = domain.OfframpHKDEntryMode(entryMode)
	u.UsageType = domain.OfframpHKDUsageType(usageType)
	u.UsedHKD = nullStrPtr(usedHKD)
	u.SpendCNY = nullStrPtr(spendCNY)
	u.FXReceivedCNY = nullStrPtr(fxCNY)
	u.LockedCashbackRate = nullStrPtr(lockedRate)
	if txCount.Valid {
		v := int(txCount.Int64)
		u.LedgerTxCount = &v
	}
	if syncedAt.Valid {
		t := syncedAt.Time
		u.LedgerSyncedAt = &t
	}
	u.ImportKey = nullStrPtr(importKey)
	u.PinnedSplits = []domain.OfframpHKDPinnedSplit{}
	return u, nil
}

func (s *Store) ListOfframpHKDUsages(ctx context.Context) ([]domain.OfframpHKDUsage, error) {
	return listOfframpHKDUsagesQ(ctx, s.db)
}

func listOfframpHKDUsagesQ(ctx context.Context, q querier) ([]domain.OfframpHKDUsage, error) {
	rows, err := queryRows(ctx, q, `SELECT `+offrampHKDUsageCols+` FROM offramp_hkd_usages ORDER BY seq_no ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list offramp hkd usages: %w", err)
	}
	defer rows.Close()
	items := []domain.OfframpHKDUsage{}
	indexByID := make(map[int64]int)
	for rows.Next() {
		u, err := scanOfframpHKDUsage(rows)
		if err != nil {
			return nil, err
		}
		indexByID[u.ID] = len(items)
		items = append(items, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	splitRows, err := queryRows(
		ctx,
		q,
		`SELECT id, usage_id, batch_code, allocated_hkd::text, sort_order
FROM offramp_hkd_pinned_splits
ORDER BY usage_id ASC, sort_order ASC, id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list offramp pinned splits: %w", err)
	}
	defer splitRows.Close()
	for splitRows.Next() {
		var sp domain.OfframpHKDPinnedSplit
		if err := splitRows.Scan(&sp.ID, &sp.UsageID, &sp.BatchCode, &sp.AllocatedHKD, &sp.SortOrder); err != nil {
			return nil, err
		}
		if idx, ok := indexByID[sp.UsageID]; ok {
			items[idx].PinnedSplits = append(items[idx].PinnedSplits, sp)
		}
	}
	return items, splitRows.Err()
}

type OfframpHKDPinnedSplitInput struct {
	BatchCode    string
	AllocatedHKD string
}

type OfframpHKDUsageInput struct {
	SeqNo              *int
	ImportKey          string
	EntryMode          domain.OfframpHKDEntryMode
	PeriodInput        string
	UsageType          domain.OfframpHKDUsageType
	ChannelCode        string
	UsedHKD            *string
	SpendCNY           *string
	FXReceivedCNY      *string
	LockedCashbackRate *string
	PinnedBatchCode    string
	PinnedSplits       []OfframpHKDPinnedSplitInput
	LedgerTxCount      *int
	MarkLedgerSynced   bool
	Note               string
	AuditNote          string
}

func (s *Store) CreateOfframpHKDUsage(ctx context.Context, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	var out domain.OfframpHKDUsage
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		seqNo := 0
		if in.SeqNo != nil && *in.SeqNo > 0 {
			seqNo = *in.SeqNo
		} else {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_hkd_usages`).Scan(&seqNo); err != nil {
				return err
			}
		}
		var syncedAt any
		if in.MarkLedgerSynced {
			syncedAt = time.Now().UTC()
		}
		var err error
		out, err = scanOfframpHKDUsage(tx.QueryRowContext(
			ctx,
			`INSERT INTO offramp_hkd_usages (
  seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd, spend_cny, fx_received_cny, locked_cashback_rate,
  pinned_batch_code, ledger_tx_count, ledger_synced_at, note, audit_note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING `+offrampHKDUsageCols,
			seqNo, string(in.EntryMode), in.PeriodInput, string(in.UsageType), in.ChannelCode,
			nullableStringArg(in.UsedHKD), nullableStringArg(in.SpendCNY), nullableStringArg(in.FXReceivedCNY),
			nullableStringArg(in.LockedCashbackRate), in.PinnedBatchCode, nullableIntArg(in.LedgerTxCount),
			syncedAt, in.Note, in.AuditNote,
		))
		if err != nil {
			return mapPGError(err, "HKD 去向流水号冲突")
		}
		splits, err := replacePinnedSplitsTx(ctx, tx, out.ID, in.PinnedSplits)
		if err != nil {
			return err
		}
		out.PinnedSplits = splits
		return nil
	})
	return out, err
}

func (s *Store) UpdateOfframpHKDUsage(ctx context.Context, id int64, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	var out domain.OfframpHKDUsage
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var syncedAtSQL string
		args := []any{
			string(in.EntryMode), in.PeriodInput, string(in.UsageType), in.ChannelCode,
			nullableStringArg(in.UsedHKD), nullableStringArg(in.SpendCNY), nullableStringArg(in.FXReceivedCNY),
			nullableStringArg(in.LockedCashbackRate), in.PinnedBatchCode, nullableIntArg(in.LedgerTxCount),
			in.Note, in.AuditNote,
		}
		if in.MarkLedgerSynced {
			syncedAtSQL = "NOW()"
		} else {
			syncedAtSQL = "ledger_synced_at"
		}
		var query string
		if in.SeqNo != nil && *in.SeqNo > 0 {
			args = append(args, *in.SeqNo, id)
			query = fmt.Sprintf(`UPDATE offramp_hkd_usages
SET entry_mode = $1, period_input = $2, usage_type = $3, channel_code = $4,
    used_hkd = $5, spend_cny = $6, fx_received_cny = $7, locked_cashback_rate = $8,
    pinned_batch_code = $9, ledger_tx_count = $10, ledger_synced_at = %s,
    note = $11, audit_note = $12, seq_no = $13, updated_at = NOW()
WHERE id = $14
RETURNING `+offrampHKDUsageCols, syncedAtSQL)
		} else {
			args = append(args, id)
			query = fmt.Sprintf(`UPDATE offramp_hkd_usages
SET entry_mode = $1, period_input = $2, usage_type = $3, channel_code = $4,
    used_hkd = $5, spend_cny = $6, fx_received_cny = $7, locked_cashback_rate = $8,
    pinned_batch_code = $9, ledger_tx_count = $10, ledger_synced_at = %s,
    note = $11, audit_note = $12, updated_at = NOW()
WHERE id = $13
RETURNING `+offrampHKDUsageCols, syncedAtSQL)
		}
		var err error
		out, err = scanOfframpHKDUsage(tx.QueryRowContext(ctx, query, args...))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: HKD 去向记录不存在", domain.ErrNotFound)
		}
		if err != nil {
			return mapPGError(err, "HKD 去向流水号冲突")
		}
		splits, err := replacePinnedSplitsTx(ctx, tx, out.ID, in.PinnedSplits)
		if err != nil {
			return err
		}
		out.PinnedSplits = splits
		return nil
	})
	return out, err
}

func (s *Store) DeleteOfframpHKDUsage(ctx context.Context, id int64) (domain.OfframpHKDUsage, error) {
	out, err := scanOfframpHKDUsage(s.queryRowContext(
		ctx,
		`DELETE FROM offramp_hkd_usages WHERE id = ? RETURNING `+offrampHKDUsageCols,
		id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: HKD 去向记录不存在", domain.ErrNotFound)
	}
	return out, err
}

func replacePinnedSplitsTx(ctx context.Context, tx *sql.Tx, usageID int64, splits []OfframpHKDPinnedSplitInput) ([]domain.OfframpHKDPinnedSplit, error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM offramp_hkd_pinned_splits WHERE usage_id = $1`, usageID); err != nil {
		return nil, err
	}
	out := make([]domain.OfframpHKDPinnedSplit, 0, len(splits))
	for i, sp := range splits {
		var saved domain.OfframpHKDPinnedSplit
		if err := tx.QueryRowContext(
			ctx,
			`INSERT INTO offramp_hkd_pinned_splits (usage_id, batch_code, allocated_hkd, sort_order)
VALUES ($1, $2, $3, $4)
RETURNING id, usage_id, batch_code, allocated_hkd::text, sort_order`,
			usageID, sp.BatchCode, sp.AllocatedHKD, i+1,
		).Scan(&saved.ID, &saved.UsageID, &saved.BatchCode, &saved.AllocatedHKD, &saved.SortOrder); err != nil {
			return nil, mapPGError(err, "原批次拆分中存在重复批次")
		}
		out = append(out, saved)
	}
	return out, nil
}

// --- USDT Usages ---

const offrampUSDTUsageCols = `id, seq_no, period_input, channel_code, spend_cny::text, gross_usdc::text,
  locked_cashback_rate::text, ledger_tx_count, ledger_synced_at, import_source, import_key, note, created_at, updated_at`

func scanOfframpUSDTUsage(row rowScanner) (domain.OfframpUSDTUsage, error) {
	var (
		u          domain.OfframpUSDTUsage
		lockedRate sql.NullString
		txCount    sql.NullInt64
		syncedAt   sql.NullTime
		importKey  sql.NullString
	)
	if err := row.Scan(
		&u.ID, &u.SeqNo, &u.PeriodInput, &u.ChannelCode, &u.SpendCNY, &u.GrossUSDC,
		&lockedRate, &txCount, &syncedAt, &u.ImportSource, &importKey, &u.Note, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return u, err
	}
	u.LockedCashbackRate = nullStrPtr(lockedRate)
	if txCount.Valid {
		v := int(txCount.Int64)
		u.LedgerTxCount = &v
	}
	if syncedAt.Valid {
		t := syncedAt.Time
		u.LedgerSyncedAt = &t
	}
	u.ImportKey = nullStrPtr(importKey)
	return u, nil
}

func (s *Store) ListOfframpUSDTUsages(ctx context.Context) ([]domain.OfframpUSDTUsage, error) {
	return listOfframpUSDTUsagesQ(ctx, s.db)
}

func listOfframpUSDTUsagesQ(ctx context.Context, q querier) ([]domain.OfframpUSDTUsage, error) {
	rows, err := queryRows(ctx, q, `SELECT `+offrampUSDTUsageCols+` FROM offramp_usdt_usages ORDER BY seq_no ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list offramp usdt usages: %w", err)
	}
	defer rows.Close()
	items := []domain.OfframpUSDTUsage{}
	for rows.Next() {
		item, err := scanOfframpUSDTUsage(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type OfframpUSDTUsageInput struct {
	SeqNo              *int
	ImportKey          string
	PeriodInput        string
	ChannelCode        string
	SpendCNY           string
	GrossUSDC          string
	LockedCashbackRate *string
	LedgerTxCount      *int
	MarkLedgerSynced   bool
	Note               string
}

func (s *Store) CreateOfframpUSDTUsage(ctx context.Context, in OfframpUSDTUsageInput) (domain.OfframpUSDTUsage, error) {
	var out domain.OfframpUSDTUsage
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		seqNo := 0
		if in.SeqNo != nil && *in.SeqNo > 0 {
			seqNo = *in.SeqNo
		} else {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_usdt_usages`).Scan(&seqNo); err != nil {
				return err
			}
		}
		var syncedAt any
		if in.MarkLedgerSynced {
			syncedAt = time.Now().UTC()
		}
		var err error
		out, err = scanOfframpUSDTUsage(tx.QueryRowContext(
			ctx,
			`INSERT INTO offramp_usdt_usages (
  seq_no, period_input, channel_code, spend_cny, gross_usdc,
  locked_cashback_rate, ledger_tx_count, ledger_synced_at, note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING `+offrampUSDTUsageCols,
			seqNo, in.PeriodInput, in.ChannelCode, in.SpendCNY, in.GrossUSDC,
			nullableStringArg(in.LockedCashbackRate), nullableIntArg(in.LedgerTxCount), syncedAt, in.Note,
		))
		if err != nil {
			return mapPGError(err, "USDT 去向流水号冲突")
		}
		return nil
	})
	return out, err
}

func (s *Store) UpdateOfframpUSDTUsage(ctx context.Context, id int64, in OfframpUSDTUsageInput) (domain.OfframpUSDTUsage, error) {
	syncedExpr := "ledger_synced_at"
	if in.MarkLedgerSynced {
		syncedExpr = "NOW()"
	}
	var (
		out domain.OfframpUSDTUsage
		err error
	)
	if in.SeqNo != nil && *in.SeqNo > 0 {
		out, err = scanOfframpUSDTUsage(s.queryRowContext(
			ctx,
			fmt.Sprintf(`UPDATE offramp_usdt_usages
SET period_input = ?, channel_code = ?, spend_cny = ?, gross_usdc = ?,
    locked_cashback_rate = ?, ledger_tx_count = ?, ledger_synced_at = %s,
    note = ?, seq_no = ?, updated_at = NOW()
WHERE id = ?
RETURNING `+offrampUSDTUsageCols, syncedExpr),
			in.PeriodInput, in.ChannelCode, in.SpendCNY, in.GrossUSDC,
			nullableStringArg(in.LockedCashbackRate), nullableIntArg(in.LedgerTxCount),
			in.Note, *in.SeqNo, id,
		))
	} else {
		out, err = scanOfframpUSDTUsage(s.queryRowContext(
			ctx,
			fmt.Sprintf(`UPDATE offramp_usdt_usages
SET period_input = ?, channel_code = ?, spend_cny = ?, gross_usdc = ?,
    locked_cashback_rate = ?, ledger_tx_count = ?, ledger_synced_at = %s,
    note = ?, updated_at = NOW()
WHERE id = ?
RETURNING `+offrampUSDTUsageCols, syncedExpr),
			in.PeriodInput, in.ChannelCode, in.SpendCNY, in.GrossUSDC,
			nullableStringArg(in.LockedCashbackRate), nullableIntArg(in.LedgerTxCount),
			in.Note, id,
		))
	}
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: USDT 去向记录不存在", domain.ErrNotFound)
	}
	if err != nil {
		return out, mapPGError(err, "USDT 去向流水号冲突")
	}
	return out, nil
}

func (s *Store) DeleteOfframpUSDTUsage(ctx context.Context, id int64) (domain.OfframpUSDTUsage, error) {
	out, err := scanOfframpUSDTUsage(s.queryRowContext(
		ctx,
		`DELETE FROM offramp_usdt_usages WHERE id = ? RETURNING `+offrampUSDTUsageCols,
		id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: USDT 去向记录不存在", domain.ErrNotFound)
	}
	return out, err
}

// --- Cashback Reconciliations ---

const offrampReconCols = `id, channel_code, to_char(reconcile_date, 'YYYY-MM-DD'),
  app_total_cashback_usd::text, redeemed_usdc::text, unredeemed_usd::text,
  redeemed_token_qty::text, import_source, import_key, note, created_at, updated_at`

func scanOfframpRecon(row rowScanner) (domain.OfframpCashbackReconciliation, error) {
	var (
		r         domain.OfframpCashbackReconciliation
		token     sql.NullString
		importKey sql.NullString
	)
	if err := row.Scan(
		&r.ID, &r.ChannelCode, &r.ReconcileDate,
		&r.AppTotalCashbackUSD, &r.RedeemedUSDC, &r.UnredeemedUSD,
		&token, &r.ImportSource, &importKey, &r.Note, &r.CreatedAt, &r.UpdatedAt,
	); err != nil {
		return r, err
	}
	r.RedeemedTokenQty = nullStrPtr(token)
	r.ImportKey = nullStrPtr(importKey)
	return r, nil
}

func (s *Store) ListOfframpReconciliations(ctx context.Context) ([]domain.OfframpCashbackReconciliation, error) {
	return listOfframpReconciliationsQ(ctx, s.db)
}

func listOfframpReconciliationsQ(ctx context.Context, q querier) ([]domain.OfframpCashbackReconciliation, error) {
	rows, err := queryRows(ctx, q, `SELECT `+offrampReconCols+` FROM offramp_cashback_reconciliations ORDER BY reconcile_date ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list offramp reconciliations: %w", err)
	}
	defer rows.Close()
	items := []domain.OfframpCashbackReconciliation{}
	for rows.Next() {
		item, err := scanOfframpRecon(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type OfframpReconciliationInput struct {
	ImportKey           string
	ChannelCode         string
	ReconcileDate       string
	AppTotalCashbackUSD string
	RedeemedUSDC        string
	UnredeemedUSD       string
	RedeemedTokenQty    *string
	Note                string
}

func (s *Store) CreateOfframpReconciliation(ctx context.Context, in OfframpReconciliationInput) (domain.OfframpCashbackReconciliation, error) {
	out, err := scanOfframpRecon(s.queryRowContext(
		ctx,
		`INSERT INTO offramp_cashback_reconciliations (
  channel_code, reconcile_date, app_total_cashback_usd, redeemed_usdc, unredeemed_usd, redeemed_token_qty, note
) VALUES (?, ?::date, ?, ?, ?, ?, ?)
RETURNING `+offrampReconCols,
		in.ChannelCode, in.ReconcileDate, in.AppTotalCashbackUSD, in.RedeemedUSDC, in.UnredeemedUSD,
		nullableStringArg(in.RedeemedTokenQty), in.Note,
	))
	if err != nil {
		return out, mapPGError(err, "创建返现核对记录失败")
	}
	return out, nil
}

func (s *Store) UpdateOfframpReconciliation(ctx context.Context, id int64, in OfframpReconciliationInput) (domain.OfframpCashbackReconciliation, error) {
	out, err := scanOfframpRecon(s.queryRowContext(
		ctx,
		`UPDATE offramp_cashback_reconciliations
SET channel_code = ?, reconcile_date = ?::date, app_total_cashback_usd = ?, redeemed_usdc = ?,
    unredeemed_usd = ?, redeemed_token_qty = ?, note = ?, updated_at = NOW()
WHERE id = ?
RETURNING `+offrampReconCols,
		in.ChannelCode, in.ReconcileDate, in.AppTotalCashbackUSD, in.RedeemedUSDC,
		in.UnredeemedUSD, nullableStringArg(in.RedeemedTokenQty), in.Note, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: 返现核对记录不存在", domain.ErrNotFound)
	}
	if err != nil {
		return out, mapPGError(err, "更新返现核对记录失败")
	}
	return out, nil
}

func (s *Store) DeleteOfframpReconciliation(ctx context.Context, id int64) error {
	res, err := s.execContext(ctx, `DELETE FROM offramp_cashback_reconciliations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 返现核对记录不存在", domain.ErrNotFound)
	}
	return nil
}

// --- Ledger Sync Aggregation (transactions + trip_expenses) ---

type OfframpLedgerSyncParams struct {
	ChannelCode        string
	AccountID          int64
	AccountName        string
	StartTime          time.Time
	EndTime            time.Time
	StartDate          string
	EndDate            string
	Location           *time.Location
	IncludeTrips       bool
	IsWholeMonthQuery  bool
	ExpectedCurrencies []string
	CashbackRules      []domain.OfframpCashbackRule
	ForeignMaxScale    int
}

func (s *Store) PreviewOfframpLedgerSync(ctx context.Context, p OfframpLedgerSyncParams) (domain.OfframpLedgerSyncPreview, error) {
	validatedExpected, err := domain.ValidateEquivalentCurrencies(p.ExpectedCurrencies)
	if err != nil {
		return domain.OfframpLedgerSyncPreview{}, err
	}
	expectedSet := make(map[string]bool, len(validatedExpected))
	for _, cu := range validatedExpected {
		expectedSet[cu] = true
	}

	loc := p.Location
	if loc == nil {
		loc = time.UTC
	}

	type rawItem struct {
		ts        time.Time
		localDate string
		item      domain.OfframpLedgerSyncItem
	}
	var rawItems []rawItem

	// 1. Main ledger expenses (exclude trip_settlement so trip expenses are never double-counted)
	txRows, err := s.queryContext(
		ctx,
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
		p.AccountID, p.StartTime.UTC(), p.EndTime.UTC(),
	)
	if err != nil {
		return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("query transactions for ledger sync: %w", err)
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
			return domain.OfframpLedgerSyncPreview{}, err
		}
		rawItems = append(rawItems, rawItem{
			ts:        occurredAt,
			localDate: occurredAt.In(loc).Format("2006-01-02"),
			item: domain.OfframpLedgerSyncItem{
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
		return domain.OfframpLedgerSyncPreview{}, err
	}

	// 2. Trip expenses (when includeTrips == true)
	if p.IncludeTrips {
		tripRows, err := s.queryContext(
			ctx,
			`SELECT te.id, te.trip_id, tr.name, te.occurred_at, c.name, c.emoji,
  te.amount_cny::numeric(12, 2)::text, te.fee_cny::numeric(12, 2)::text, te.foreign_amount::text, te.foreign_currency, te.note
FROM trip_expenses te
JOIN trips tr ON tr.id = te.trip_id
JOIN categories c ON c.id = te.category_id
WHERE te.account_id = ?
  AND te.occurred_at >= ?
  AND te.occurred_at < ?
ORDER BY te.occurred_at ASC, te.id ASC`,
			p.AccountID, p.StartTime.UTC(), p.EndTime.UTC(),
		)
		if err != nil {
			return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("query trip_expenses for ledger sync: %w", err)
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
				return domain.OfframpLedgerSyncPreview{}, err
			}
			tid := tripID
			rawItems = append(rawItems, rawItem{
				ts:        occurredAt,
				localDate: occurredAt.In(loc).Format("2006-01-02"),
				item: domain.OfframpLedgerSyncItem{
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
		if err := tripRows.Err(); err != nil {
			return domain.OfframpLedgerSyncPreview{}, err
		}
	}

	sort.Slice(rawItems, func(i, j int) bool {
		if !rawItems[i].ts.Equal(rawItems[j].ts) {
			return rawItems[i].ts.Before(rawItems[j].ts)
		}
		if rawItems[i].item.Source != rawItems[j].item.Source {
			return rawItems[i].item.Source < rawItems[j].item.Source
		}
		return rawItems[i].item.ID < rawItems[j].item.ID
	})

	// If no expected currencies were provided (account-only sync on a CNY account),
	// refuse to silently sum non-equivalent foreign currencies together.
	if len(expectedSet) == 0 {
		detectedSet := make(map[string]bool)
		var detected []string
		for _, r := range rawItems {
			if r.item.ForeignAmount != nil && r.item.ForeignCurrency != nil {
				if fr, ok := new(big.Rat).SetString(*r.item.ForeignAmount); ok && fr.Sign() > 0 {
					cur := strings.ToUpper(strings.TrimSpace(*r.item.ForeignCurrency))
					if cur != "" && !detectedSet[cur] {
						detectedSet[cur] = true
						detected = append(detected, cur)
					}
				}
			}
		}
		sort.Strings(detected)
		if _, err := domain.ValidateEquivalentCurrencies(detected); err != nil {
			return domain.OfframpLedgerSyncPreview{}, fmt.Errorf(
				"%w: 该账户在所选区间存在多种非等值外币（%s），请指定目标币种 (currency) 或选择对应渠道后再同步",
				domain.ErrBadRequest, strings.Join(detected, ", "),
			)
		}
		validatedExpected = detected
		for _, cu := range detected {
			expectedSet[cu] = true
		}
	}

	preview := domain.OfframpLedgerSyncPreview{
		ChannelCode:        p.ChannelCode,
		AccountID:          p.AccountID,
		AccountName:        p.AccountName,
		StartDate:          p.StartDate,
		EndDate:            p.EndDate,
		IncludeTrips:       p.IncludeTrips,
		ExpectedCurrencies: validatedExpected,
		Items:              []domain.OfframpLedgerSyncItem{},
		UnmatchedItems:     []domain.OfframpLedgerSyncItem{},
		Segments:           []domain.OfframpLedgerSyncSegment{},
	}

	type matchedEntry struct {
		localDate  string
		item       domain.OfframpLedgerSyncItem
		netRat     *big.Rat
		feeRat     *big.Rat
		foreignRat *big.Rat
	}
	var matchedEntries []matchedEntry

	// Offramp sync uses actual trade price (amount_cny - fee_cny) so payment-channel
	// fees count toward off-ramping friction / FX loss rather than realized goods value.
	matchedCNY := new(big.Rat)
	matchedFeeCNY := new(big.Rat)
	matchedForeign := new(big.Rat)
	unmatchedCNY := new(big.Rat)

	for _, r := range rawItems {
		it := r.item
		cnyRat, _ := new(big.Rat).SetString(it.AmountCNY)
		if cnyRat == nil {
			cnyRat = new(big.Rat)
		}
		feeRat, _ := new(big.Rat).SetString(it.FeeCNY)
		if feeRat == nil || feeRat.Sign() < 0 {
			feeRat = new(big.Rat)
		}
		netRat := new(big.Rat).Sub(cnyRat, feeRat)
		if netRat.Sign() < 0 {
			netRat = new(big.Rat)
		}
		it.FeeCNY = formatRatFixedStore(feeRat, 2)
		it.NetCNY = formatRatFixedStore(netRat, 2)

		matched := false
		var foreignRat *big.Rat
		if it.ForeignAmount != nil && it.ForeignCurrency != nil {
			cur := strings.ToUpper(strings.TrimSpace(*it.ForeignCurrency))
			if expectedSet[cur] {
				if fr, ok := new(big.Rat).SetString(*it.ForeignAmount); ok && fr.Sign() > 0 {
					foreignRat = fr
					matched = true
				}
			}
		}

		if matched {
			preview.Items = append(preview.Items, it)
			preview.MatchedCount++
			if it.Source == "transaction" {
				preview.MainLedgerCount++
			} else {
				preview.TripExpenseCount++
			}
			matchedCNY.Add(matchedCNY, netRat)
			matchedFeeCNY.Add(matchedFeeCNY, feeRat)
			matchedForeign.Add(matchedForeign, foreignRat)
			matchedEntries = append(matchedEntries, matchedEntry{
				localDate:  r.localDate,
				item:       it,
				netRat:     netRat,
				feeRat:     feeRat,
				foreignRat: foreignRat,
			})
		} else {
			preview.UnmatchedItems = append(preview.UnmatchedItems, it)
			preview.UnmatchedCount++
			unmatchedCNY.Add(unmatchedCNY, netRat)
		}
	}

	scale := p.ForeignMaxScale
	if scale <= 0 {
		scale = 2
	}
	preview.MatchedCNYTotal = formatRatFixedStore(matchedCNY, 2)
	preview.MatchedFeeCNYTotal = formatRatFixedStore(matchedFeeCNY, 2)
	preview.MatchedForeignTotal = formatRatTrimmedStore(matchedForeign, 2, scale)
	preview.UnmatchedCNYTotal = formatRatFixedStore(unmatchedCNY, 2)

	// Partition [StartDate, EndDate] by calendar month boundaries and channel cashback rule
	// effective dates so cross-month or cross-rate selections cannot be mispriced as a single date.
	type dateRange struct {
		start string
		end   string
	}
	subRanges := splitLedgerSyncRanges(p.StartDate, p.EndDate, p.CashbackRules)
	totalRangeCount := len(subRanges)
	var activeSubRanges []dateRange
	for _, r := range subRanges {
		activeSubRanges = append(activeSubRanges, dateRange{start: r.start, end: r.end})
	}

	distinctMonths := make(map[string]bool)
	distinctRateKeys := make(map[string]bool)
	for _, sr := range activeSubRanges {
		segCNY := new(big.Rat)
		segFeeCNY := new(big.Rat)
		segForeign := new(big.Rat)
		segMain := 0
		segTrip := 0
		segItems := make([]domain.OfframpLedgerSyncItem, 0)
		for _, me := range matchedEntries {
			if me.localDate >= sr.start && me.localDate <= sr.end {
				segItems = append(segItems, me.item)
				segCNY.Add(segCNY, me.netRat)
				segFeeCNY.Add(segFeeCNY, me.feeRat)
				segForeign.Add(segForeign, me.foreignRat)
				if me.item.Source == "transaction" {
					segMain++
				} else {
					segTrip++
				}
			}
		}
		if len(segItems) == 0 {
			continue
		}
		monthKey := sr.start[:7]
		distinctMonths[monthKey] = true

		var (
			cbRate  *string
			effDate string
		)
		if matchedRule := findEffectiveCashbackRule(p.CashbackRules, sr.end); matchedRule != nil {
			rVal := matchedRule.Rate
			cbRate = &rVal
			effDate = matchedRule.EffectiveDate
			distinctRateKeys[effDate+"|"+rVal] = true
		}

		periodInput := sr.end
		if p.IsWholeMonthQuery && totalRangeCount == 1 {
			periodInput = monthKey
		}

		preview.Segments = append(preview.Segments, domain.OfframpLedgerSyncSegment{
			PeriodInput:         periodInput,
			StartDate:           sr.start,
			EndDate:             sr.end,
			MonthKey:            monthKey,
			CashbackRate:        cbRate,
			RateEffectiveDate:   effDate,
			MatchedCount:        len(segItems),
			MainLedgerCount:     segMain,
			TripExpenseCount:    segTrip,
			MatchedCNYTotal:     formatRatFixedStore(segCNY, 2),
			MatchedFeeCNYTotal:  formatRatFixedStore(segFeeCNY, 2),
			MatchedForeignTotal: formatRatTrimmedStore(segForeign, 2, scale),
			Items:               segItems,
		})
	}

	preview.HasMultipleSegments = len(preview.Segments) > 1
	preview.CrossesMonth = len(distinctMonths) > 1 || p.StartDate[:7] != p.EndDate[:7]
	if len(distinctRateKeys) > 1 {
		preview.CrossesRateChange = true
	} else {
		for _, r := range p.CashbackRules {
			if r.EffectiveDate > p.StartDate && r.EffectiveDate <= p.EndDate {
				preview.CrossesRateChange = true
				break
			}
		}
	}

	return preview, nil
}

type syncDateRange struct {
	start string
	end   string
}

func splitLedgerSyncRanges(startDate, endDate string, rules []domain.OfframpCashbackRule) []syncDateRange {
	st, err1 := time.Parse("2006-01-02", startDate)
	et, err2 := time.Parse("2006-01-02", endDate)
	if err1 != nil || err2 != nil || et.Before(st) {
		return []syncDateRange{{start: startDate, end: endDate}}
	}

	cutSet := make(map[string]bool)
	// Month boundaries strictly inside (startDate, endDate]
	curMonth := time.Date(st.Year(), st.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	for !curMonth.After(et) {
		cutSet[curMonth.Format("2006-01-02")] = true
		curMonth = curMonth.AddDate(0, 1, 0)
	}
	// Cashback rule effective dates strictly inside (startDate, endDate]
	for _, r := range rules {
		if r.EffectiveDate > startDate && r.EffectiveDate <= endDate {
			cutSet[r.EffectiveDate] = true
		}
	}

	cuts := make([]string, 0, len(cutSet))
	for d := range cutSet {
		cuts = append(cuts, d)
	}
	sort.Strings(cuts)

	ranges := make([]syncDateRange, 0, len(cuts)+1)
	curStart := startDate
	for _, cut := range cuts {
		cutTime, err := time.Parse("2006-01-02", cut)
		if err != nil {
			continue
		}
		prevEnd := cutTime.AddDate(0, 0, -1).Format("2006-01-02")
		if curStart <= prevEnd {
			ranges = append(ranges, syncDateRange{start: curStart, end: prevEnd})
		}
		curStart = cut
	}
	if curStart <= endDate {
		ranges = append(ranges, syncDateRange{start: curStart, end: endDate})
	}
	return ranges
}

func findEffectiveCashbackRule(rules []domain.OfframpCashbackRule, dateStr string) *domain.OfframpCashbackRule {
	var matched *domain.OfframpCashbackRule
	for i := range rules {
		if rules[i].EffectiveDate <= dateStr {
			if matched == nil || rules[i].EffectiveDate >= matched.EffectiveDate {
				matched = &rules[i]
			}
		}
	}
	return matched
}

// --- Atomic Bulk Import ---

type OfframpBulkImportPayload struct {
	ReplaceExisting           bool
	DryRun                    bool
	ImportSource              string
	ExpectedOverview          map[string]string
	MonthlyFXLossAllowanceCNY *string
	Channels                  []OfframpChannelImportItem
	CashbackRules             []OfframpCashbackRuleInput
	CostPeriods               []OfframpCostPeriodInput
	Batches                   []OfframpBatchInput
	HKDUsages                 []OfframpHKDUsageInput
	USDTUsages                []OfframpUSDTUsageInput
	Reconciliations           []OfframpReconciliationInput
}

type OfframpChannelImportItem struct {
	Code           string
	Name           string
	UsageScope     domain.OfframpUsageScope
	Currency       string
	SyncCurrencies string
	AccountName    string
	SortOrder      int
}

type OfframpImportCounts struct {
	CostPeriods     int
	Batches         int
	HKDUsages       int
	USDTUsages      int
	CashbackRules   int
	Reconciliations int
}

func (s *Store) ImportOfframpData(ctx context.Context, payload OfframpBulkImportPayload) (OfframpImportCounts, domain.OfframpWorkspace, int, error) {
	var (
		counts        OfframpImportCounts
		ws            domain.OfframpWorkspace
		parityChecked int
	)
	importSource := strings.TrimSpace(payload.ImportSource)
	if importSource == "" {
		importSource = "import"
	}

	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if payload.ReplaceExisting {
			for _, tbl := range []string{
				"offramp_hkd_pinned_splits",
				"offramp_hkd_usages",
				"offramp_usdt_usages",
				"offramp_batches",
				"offramp_cost_periods",
				"offramp_cashback_reconciliations",
			} {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+tbl); err != nil {
					return fmt.Errorf("clear %s: %w", tbl, err)
				}
			}
			if len(payload.CashbackRules) > 0 {
				if _, err := tx.ExecContext(ctx, "DELETE FROM offramp_cashback_rules"); err != nil {
					return fmt.Errorf("clear offramp_cashback_rules: %w", err)
				}
			}
		}

		if payload.MonthlyFXLossAllowanceCNY != nil {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_settings (id, monthly_fx_loss_allowance_cny, updated_at)
VALUES (1, $1, NOW())
ON CONFLICT (id) DO UPDATE SET monthly_fx_loss_allowance_cny = EXCLUDED.monthly_fx_loss_allowance_cny, updated_at = NOW()`,
				*payload.MonthlyFXLossAllowanceCNY,
			); err != nil {
				return mapPGError(err, "导入出金参数失败")
			}
		}

		accList, err := listAccounts(ctx, tx, true)
		if err != nil {
			return err
		}

		for _, ch := range payload.Channels {
			var accID *int64
			if strings.TrimSpace(ch.AccountName) != "" {
				if found, ok := findAccountInList(accList, ch.AccountName); ok {
					id := found.ID
					accID = &id
				}
			}
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_channels (code, name, usage_scope, currency, sync_currencies, account_id, sort_order, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE)
ON CONFLICT (code) DO UPDATE
  SET name = EXCLUDED.name,
      usage_scope = EXCLUDED.usage_scope,
      currency = EXCLUDED.currency,
      sync_currencies = EXCLUDED.sync_currencies,
      account_id = COALESCE(EXCLUDED.account_id, offramp_channels.account_id),
      sort_order = EXCLUDED.sort_order`,
				ch.Code, ch.Name, string(ch.UsageScope), ch.Currency, ch.SyncCurrencies, nullableInt64Arg(accID), ch.SortOrder,
			); err != nil {
				return mapPGError(err, "导入渠道失败")
			}
		}

		for _, r := range payload.CashbackRules {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_cashback_rules (channel_code, effective_date, rate, note)
VALUES ($1, $2::date, $3, $4)
ON CONFLICT (channel_code, effective_date) DO UPDATE
  SET rate = EXCLUDED.rate, note = EXCLUDED.note`,
				r.ChannelCode, r.EffectiveDate, r.Rate, r.Note,
			); err != nil {
				return mapPGError(err, "导入返现规则失败")
			}
			counts.CashbackRules++
		}

		for _, cp := range payload.CostPeriods {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_cost_periods (period_code, invested_cny, purchased_usdt, manual_out_cost, note)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (period_code) DO UPDATE
  SET invested_cny = EXCLUDED.invested_cny,
      purchased_usdt = EXCLUDED.purchased_usdt,
      manual_out_cost = EXCLUDED.manual_out_cost,
      note = EXCLUDED.note,
      updated_at = NOW()`,
				cp.PeriodCode, cp.InvestedCNY, cp.PurchasedUSDT, nullableStringArg(cp.ManualOutCost), cp.Note,
			); err != nil {
				return mapPGError(err, "导入成本期次失败")
			}
			counts.CostPeriods++
		}

		for _, b := range payload.Batches {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_batches (
  batch_code, withdrawal_date, route_source, route_type, record_status,
  platform, start_usdt, cost_period_code, kraken_currency,
  kraken_gross_amount, kraken_trade_fee, kraken_withdraw_fee,
  wise_deposit_amount, wise_arrival_amount, wise_fee, effective_pool_date, note
) VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::date, $17)
ON CONFLICT (batch_code) DO UPDATE
  SET withdrawal_date = EXCLUDED.withdrawal_date,
      route_source = EXCLUDED.route_source,
      route_type = EXCLUDED.route_type,
      record_status = EXCLUDED.record_status,
      platform = EXCLUDED.platform,
      start_usdt = EXCLUDED.start_usdt,
      cost_period_code = EXCLUDED.cost_period_code,
      kraken_currency = EXCLUDED.kraken_currency,
      kraken_gross_amount = EXCLUDED.kraken_gross_amount,
      kraken_trade_fee = EXCLUDED.kraken_trade_fee,
      kraken_withdraw_fee = EXCLUDED.kraken_withdraw_fee,
      wise_deposit_amount = EXCLUDED.wise_deposit_amount,
      wise_arrival_amount = EXCLUDED.wise_arrival_amount,
      wise_fee = EXCLUDED.wise_fee,
      effective_pool_date = EXCLUDED.effective_pool_date,
      note = EXCLUDED.note,
      updated_at = NOW()`,
				b.BatchCode, b.WithdrawalDate, b.RouteSource, string(b.RouteType), string(b.RecordStatus),
				b.Platform, b.StartUSDT, b.CostPeriodCode, b.KrakenCurrency,
				nullableStringArg(b.KrakenGrossAmount), nullableStringArg(b.KrakenTradeFee), nullableStringArg(b.KrakenWithdrawFee),
				nullableStringArg(b.WiseDepositAmount), nullableStringArg(b.WiseArrivalAmount), nullableStringArg(b.WiseFee),
				nullableStringArg(b.EffectivePoolDate), b.Note,
			); err != nil {
				return mapPGError(err, "导入出金批次失败")
			}
			counts.Batches++
		}

		var conflicts []string
		hkdAutoOcc := make(map[string]int)
		for _, u := range payload.HKDUsages {
			importKey := strings.TrimSpace(u.ImportKey)
			if importKey == "" {
				if u.SeqNo != nil && *u.SeqNo > 0 {
					importKey = fmt.Sprintf("hkd:seq:%d", *u.SeqNo)
				} else {
					fp := fingerprintHKDUsage(u)
					hkdAutoOcc[fp]++
					importKey = fmt.Sprintf("hkd:auto:%s#%d", fp, hkdAutoOcc[fp])
				}
			}

			var existingID int64
			var existingSeq int
			findErr := tx.QueryRowContext(
				ctx,
				`SELECT id, seq_no FROM offramp_hkd_usages WHERE import_source = $1 AND import_key = $2`,
				importSource, importKey,
			).Scan(&existingID, &existingSeq)
			if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
				return findErr
			}

			if findErr == nil {
				targetSeq := existingSeq
				if u.SeqNo != nil && *u.SeqNo > 0 && *u.SeqNo != existingSeq {
					var (
						otherID     int64
						otherPeriod string
						otherSource string
						otherKey    sql.NullString
					)
					chkErr := tx.QueryRowContext(
						ctx,
						`SELECT id, period_input, import_source, import_key FROM offramp_hkd_usages WHERE seq_no = $1 AND id <> $2`,
						*u.SeqNo, existingID,
					).Scan(&otherID, &otherPeriod, &otherSource, &otherKey)
					if chkErr == nil {
						conflicts = append(conflicts, fmt.Sprintf(
							"HKD去向 seqNo=%d 与现有记录 HK-%04d（%s，来源:%s）冲突",
							*u.SeqNo, *u.SeqNo, otherPeriod, describeImportOrigin(otherSource, otherKey),
						))
						continue
					}
					if !errors.Is(chkErr, sql.ErrNoRows) {
						return chkErr
					}
					targetSeq = *u.SeqNo
				}

				if _, err := tx.ExecContext(
					ctx,
					`UPDATE offramp_hkd_usages
SET seq_no = $1, entry_mode = $2, period_input = $3, usage_type = $4, channel_code = $5,
    used_hkd = $6, spend_cny = $7, fx_received_cny = $8, locked_cashback_rate = $9,
    pinned_batch_code = $10, ledger_tx_count = $11, note = $12, audit_note = $13, updated_at = NOW()
WHERE id = $14`,
					targetSeq, string(u.EntryMode), u.PeriodInput, string(u.UsageType), u.ChannelCode,
					nullableStringArg(u.UsedHKD), nullableStringArg(u.SpendCNY), nullableStringArg(u.FXReceivedCNY),
					nullableStringArg(u.LockedCashbackRate), u.PinnedBatchCode, nullableIntArg(u.LedgerTxCount),
					u.Note, u.AuditNote, existingID,
				); err != nil {
					return mapPGError(err, "更新已导入 HKD 去向失败")
				}
				if _, err := replacePinnedSplitsTx(ctx, tx, existingID, u.PinnedSplits); err != nil {
					return err
				}
				counts.HKDUsages++
				continue
			}

			seqNo := 0
			if u.SeqNo != nil && *u.SeqNo > 0 {
				var (
					existID     int64
					existPeriod string
					existSource string
					existKey    sql.NullString
				)
				chkErr := tx.QueryRowContext(
					ctx,
					`SELECT id, period_input, import_source, import_key FROM offramp_hkd_usages WHERE seq_no = $1`,
					*u.SeqNo,
				).Scan(&existID, &existPeriod, &existSource, &existKey)
				if chkErr == nil {
					conflicts = append(conflicts, fmt.Sprintf(
						"HKD去向 seqNo=%d 与现有记录 HK-%04d（%s，来源:%s）冲突",
						*u.SeqNo, *u.SeqNo, existPeriod, describeImportOrigin(existSource, existKey),
					))
					continue
				}
				if !errors.Is(chkErr, sql.ErrNoRows) {
					return chkErr
				}
				seqNo = *u.SeqNo
			} else {
				if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_hkd_usages`).Scan(&seqNo); err != nil {
					return err
				}
			}

			var usageID int64
			if err := tx.QueryRowContext(
				ctx,
				`INSERT INTO offramp_hkd_usages (
  seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd, spend_cny, fx_received_cny, locked_cashback_rate,
  pinned_batch_code, ledger_tx_count, import_source, import_key, note, audit_note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING id`,
				seqNo, string(u.EntryMode), u.PeriodInput, string(u.UsageType), u.ChannelCode,
				nullableStringArg(u.UsedHKD), nullableStringArg(u.SpendCNY), nullableStringArg(u.FXReceivedCNY),
				nullableStringArg(u.LockedCashbackRate), u.PinnedBatchCode, nullableIntArg(u.LedgerTxCount),
				importSource, importKey, u.Note, u.AuditNote,
			).Scan(&usageID); err != nil {
				return mapPGError(err, "导入 HKD 去向失败")
			}
			if _, err := replacePinnedSplitsTx(ctx, tx, usageID, u.PinnedSplits); err != nil {
				return err
			}
			counts.HKDUsages++
		}

		usdtAutoOcc := make(map[string]int)
		for _, u := range payload.USDTUsages {
			importKey := strings.TrimSpace(u.ImportKey)
			if importKey == "" {
				if u.SeqNo != nil && *u.SeqNo > 0 {
					importKey = fmt.Sprintf("usdt:seq:%d", *u.SeqNo)
				} else {
					fp := fingerprintUSDTUsage(u)
					usdtAutoOcc[fp]++
					importKey = fmt.Sprintf("usdt:auto:%s#%d", fp, usdtAutoOcc[fp])
				}
			}

			var existingID int64
			var existingSeq int
			findErr := tx.QueryRowContext(
				ctx,
				`SELECT id, seq_no FROM offramp_usdt_usages WHERE import_source = $1 AND import_key = $2`,
				importSource, importKey,
			).Scan(&existingID, &existingSeq)
			if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
				return findErr
			}

			if findErr == nil {
				targetSeq := existingSeq
				if u.SeqNo != nil && *u.SeqNo > 0 && *u.SeqNo != existingSeq {
					var (
						otherID     int64
						otherPeriod string
						otherCNY    string
						otherSource string
						otherKey    sql.NullString
					)
					chkErr := tx.QueryRowContext(
						ctx,
						`SELECT id, period_input, spend_cny::text, import_source, import_key FROM offramp_usdt_usages WHERE seq_no = $1 AND id <> $2`,
						*u.SeqNo, existingID,
					).Scan(&otherID, &otherPeriod, &otherCNY, &otherSource, &otherKey)
					if chkErr == nil {
						conflicts = append(conflicts, fmt.Sprintf(
							"USDT去向 seqNo=%d 与现有记录 US-%04d（%s，¥%s，来源:%s）冲突",
							*u.SeqNo, *u.SeqNo, otherPeriod, otherCNY, describeImportOrigin(otherSource, otherKey),
						))
						continue
					}
					if !errors.Is(chkErr, sql.ErrNoRows) {
						return chkErr
					}
					targetSeq = *u.SeqNo
				}

				if _, err := tx.ExecContext(
					ctx,
					`UPDATE offramp_usdt_usages
SET seq_no = $1, period_input = $2, channel_code = $3, spend_cny = $4, gross_usdc = $5,
    locked_cashback_rate = $6, ledger_tx_count = $7, note = $8, updated_at = NOW()
WHERE id = $9`,
					targetSeq, u.PeriodInput, u.ChannelCode, u.SpendCNY, u.GrossUSDC,
					nullableStringArg(u.LockedCashbackRate), nullableIntArg(u.LedgerTxCount), u.Note, existingID,
				); err != nil {
					return mapPGError(err, "更新已导入 USDT 去向失败")
				}
				counts.USDTUsages++
				continue
			}

			seqNo := 0
			if u.SeqNo != nil && *u.SeqNo > 0 {
				var (
					existID     int64
					existPeriod string
					existCNY    string
					existSource string
					existKey    sql.NullString
				)
				chkErr := tx.QueryRowContext(
					ctx,
					`SELECT id, period_input, spend_cny::text, import_source, import_key FROM offramp_usdt_usages WHERE seq_no = $1`,
					*u.SeqNo,
				).Scan(&existID, &existPeriod, &existCNY, &existSource, &existKey)
				if chkErr == nil {
					conflicts = append(conflicts, fmt.Sprintf(
						"USDT去向 seqNo=%d 与现有记录 US-%04d（%s，¥%s，来源:%s）冲突",
						*u.SeqNo, *u.SeqNo, existPeriod, existCNY, describeImportOrigin(existSource, existKey),
					))
					continue
				}
				if !errors.Is(chkErr, sql.ErrNoRows) {
					return chkErr
				}
				seqNo = *u.SeqNo
			} else {
				if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_usdt_usages`).Scan(&seqNo); err != nil {
					return err
				}
			}

			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_usdt_usages (
  seq_no, period_input, channel_code, spend_cny, gross_usdc,
  locked_cashback_rate, ledger_tx_count, import_source, import_key, note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
				seqNo, u.PeriodInput, u.ChannelCode, u.SpendCNY, u.GrossUSDC,
				nullableStringArg(u.LockedCashbackRate), nullableIntArg(u.LedgerTxCount),
				importSource, importKey, u.Note,
			); err != nil {
				return mapPGError(err, "导入 USDT 去向失败")
			}
			counts.USDTUsages++
		}

		if len(conflicts) > 0 {
			return fmt.Errorf("%w: 导入存在流水号冲突，已保留原有记录：%s", domain.ErrConflict, strings.Join(conflicts, "；"))
		}

		reconAutoOcc := make(map[string]int)
		for _, rec := range payload.Reconciliations {
			importKey := strings.TrimSpace(rec.ImportKey)
			if importKey == "" {
				fp := fingerprintReconciliation(rec)
				reconAutoOcc[fp]++
				importKey = fmt.Sprintf("recon:auto:%s#%d", fp, reconAutoOcc[fp])
			}
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_cashback_reconciliations (
  channel_code, reconcile_date, app_total_cashback_usd, redeemed_usdc, unredeemed_usd,
  redeemed_token_qty, import_source, import_key, note
) VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (import_source, import_key) WHERE import_key IS NOT NULL DO UPDATE
  SET channel_code = EXCLUDED.channel_code,
      reconcile_date = EXCLUDED.reconcile_date,
      app_total_cashback_usd = EXCLUDED.app_total_cashback_usd,
      redeemed_usdc = EXCLUDED.redeemed_usdc,
      unredeemed_usd = EXCLUDED.unredeemed_usd,
      redeemed_token_qty = EXCLUDED.redeemed_token_qty,
      note = EXCLUDED.note,
      updated_at = NOW()`,
				rec.ChannelCode, rec.ReconcileDate, rec.AppTotalCashbackUSD, rec.RedeemedUSDC, rec.UnredeemedUSD,
				nullableStringArg(rec.RedeemedTokenQty), importSource, importKey, rec.Note,
			); err != nil {
				return mapPGError(err, "导入返现核对记录失败")
			}
			counts.Reconciliations++
		}

		// Recompute workspace INSIDE the transaction before commit so parity mismatches
		// or dryRun requests roll back cleanly without mutating existing records.
		raw, err := loadOfframpRawData(ctx, tx)
		if err != nil {
			return err
		}
		ws = domain.ComputeOfframpWorkspace(raw)

		if len(payload.ExpectedOverview) > 0 {
			checked, mismatches, err := verifyExpectedOverview(payload.ExpectedOverview, ws.Overview)
			if err != nil {
				return err
			}
			parityChecked = checked
			if len(mismatches) > 0 {
				return fmt.Errorf(
					"%w: 导入核对未通过（共检查 %d 项，已回滚原有台账未变更）：%s",
					domain.ErrBadRequest, checked, strings.Join(mismatches, "；"),
				)
			}
		}

		if payload.DryRun {
			return errOfframpDryRun
		}
		return nil
	})
	if errors.Is(err, errOfframpDryRun) {
		return counts, ws, parityChecked, nil
	}
	return counts, ws, parityChecked, err
}

func describeImportOrigin(source string, key sql.NullString) string {
	if !key.Valid || strings.TrimSpace(key.String) == "" {
		return "手工/网页录入"
	}
	if strings.TrimSpace(source) == "" {
		return "导入:" + key.String
	}
	return source + "/" + key.String
}

func fingerprintParts(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func strValOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func fingerprintHKDUsage(u OfframpHKDUsageInput) string {
	parts := []string{
		string(u.EntryMode), u.PeriodInput, string(u.UsageType), u.ChannelCode,
		strValOrEmpty(u.UsedHKD), strValOrEmpty(u.SpendCNY), strValOrEmpty(u.FXReceivedCNY),
		strValOrEmpty(u.LockedCashbackRate), u.PinnedBatchCode, u.Note, u.AuditNote,
	}
	for _, sp := range u.PinnedSplits {
		parts = append(parts, sp.BatchCode+"="+sp.AllocatedHKD)
	}
	return fingerprintParts(parts...)
}

func fingerprintUSDTUsage(u OfframpUSDTUsageInput) string {
	return fingerprintParts(
		u.PeriodInput, u.ChannelCode, u.SpendCNY, u.GrossUSDC,
		strValOrEmpty(u.LockedCashbackRate), u.Note,
	)
}

func fingerprintReconciliation(rec OfframpReconciliationInput) string {
	return fingerprintParts(
		rec.ChannelCode, rec.ReconcileDate, rec.AppTotalCashbackUSD,
		rec.RedeemedUSDC, rec.UnredeemedUSD, strValOrEmpty(rec.RedeemedTokenQty), rec.Note,
	)
}

func verifyExpectedOverview(expected map[string]string, ov domain.OfframpOverview) (int, []string, error) {
	actualByKey := map[string]*string{
		"poolAvgCostCnyPerUsdt": ov.PoolAvgCostCNYPerUSDT,
		"holdingUsdt":           &ov.HoldingUSDT,
		"holdingCostCny":        &ov.HoldingCostCNY,
		"realizedCostDiffCny":   &ov.RealizedCostDiffCNY,
		"monthlyAllowanceCny":   &ov.MonthlyAllowanceCNY,
		"totalAllowanceCny":     &ov.TotalAllowanceCNY,
		"remainingAllowanceCny": &ov.RemainingAllowanceCNY,
		"historicalBuyAvg":      ov.HistoricalBuyAvg,
		"totalInvestedCny":      &ov.TotalInvestedCNY,
		"totalPurchasedUsdt":    &ov.TotalPurchasedUSDT,
		"totalBatchOutUsdt":     &ov.TotalBatchOutUSDT,
		"totalDirectOutUsdt":    &ov.TotalDirectOutUSDT,
		"totalCashbackHkd":      &ov.TotalCashbackHKD,
		"totalCashbackUsdc":     &ov.TotalCashbackUSDC,
		"realizedCny":           &ov.RealizedCNY,
		"totalRealizedCostCny":  &ov.TotalRealizedCostCNY,
		"closedOfframpRate":     ov.ClosedOfframpRate,
		"conservationDiffCny":   &ov.ConservationDiffCNY,
		"hkdPoolRemainingHkd":   &ov.HKDPoolRemainingHKD,
		"hkdPoolRemainingCost":  &ov.HKDPoolRemainingCost,
		"inTransitUsdt":         &ov.InTransitUSDT,
		"inTransitCostCny":      &ov.InTransitCostCNY,
	}

	keys := make([]string, 0, len(expected))
	for k := range expected {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	tol := big.NewRat(5, 1_000_000) // 0.000005
	var mismatches []string
	checked := 0
	for _, k := range keys {
		actPtr, exists := actualByKey[k]
		if !exists {
			return 0, nil, fmt.Errorf("%w: 未知的 expectedOverview 指标 %q", domain.ErrBadRequest, k)
		}
		expVal := expected[k]
		expRat, ok := new(big.Rat).SetString(expVal)
		if !ok {
			return 0, nil, fmt.Errorf("%w: expectedOverview.%s 数值无效 (%q)", domain.ErrBadRequest, k, expVal)
		}
		checked++
		if actPtr == nil {
			mismatches = append(mismatches, fmt.Sprintf("%s: expected=%s vs actual=<nil>", k, expVal))
			continue
		}
		actRat, ok := new(big.Rat).SetString(*actPtr)
		if !ok {
			mismatches = append(mismatches, fmt.Sprintf("%s: expected=%s vs actual=%s", k, expVal, *actPtr))
			continue
		}
		diff := new(big.Rat).Abs(new(big.Rat).Sub(actRat, expRat))
		if diff.Cmp(tol) > 0 {
			mismatches = append(mismatches, fmt.Sprintf("%s: expected=%s vs actual=%s", k, expVal, *actPtr))
		}
	}
	return checked, mismatches, nil
}

// --- Small SQL helpers ---

func nullStrPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func nullableStringArg(s *string) any {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	return strings.TrimSpace(*s)
}

func nullableInt64Arg(v *int64) any {
	if v == nil || *v <= 0 {
		return nil
	}
	return *v
}

func nullableIntArg(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func formatRatFixedStore(r *big.Rat, scale int) string {
	if r == nil || r.Sign() == 0 {
		return "0." + strings.Repeat("0", scale)
	}
	neg := r.Sign() < 0
	abs := new(big.Rat).Abs(r)
	factor := big.NewInt(1)
	ten := big.NewInt(10)
	for i := 0; i < scale; i++ {
		factor.Mul(factor, ten)
	}
	num := new(big.Int).Mul(abs.Num(), factor)
	den := abs.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	intPart, fracPart := new(big.Int).QuoRem(q, factor, new(big.Int))
	sign := ""
	if neg && q.Sign() != 0 {
		sign = "-"
	}
	frac := fracPart.String()
	if len(frac) < scale {
		frac = strings.Repeat("0", scale-len(frac)) + frac
	}
	return fmt.Sprintf("%s%s.%s", sign, intPart.String(), frac)
}

func formatRatTrimmedStore(r *big.Rat, minScale, maxScale int) string {
	s := formatRatFixedStore(r, maxScale)
	dot := strings.IndexByte(s, '.')
	if dot < 0 {
		return s
	}
	frac := strings.TrimRight(s[dot+1:], "0")
	if len(frac) < minScale {
		frac += strings.Repeat("0", minScale-len(frac))
	}
	return s[:dot] + "." + frac
}
