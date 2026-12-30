package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
)

// --- Raw Workspace Loader ---

func (s *Store) LoadOfframpRawData(ctx context.Context) (domain.OfframpRawData, error) {
	var data domain.OfframpRawData

	// 1. Settings
	var settings domain.OfframpSettings
	err := s.queryRowContext(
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
	channels, err := s.ListOfframpChannels(ctx)
	if err != nil {
		return data, err
	}
	data.Channels = channels

	// 3. Cashback rules
	rules, err := s.ListOfframpCashbackRules(ctx)
	if err != nil {
		return data, err
	}
	data.CashbackRules = rules

	// 4. Cost periods
	periods, err := s.ListOfframpCostPeriods(ctx)
	if err != nil {
		return data, err
	}
	data.CostPeriods = periods

	// 5. Batches
	batches, err := s.ListOfframpBatches(ctx)
	if err != nil {
		return data, err
	}
	data.Batches = batches

	// 6. HKD usages + pinned splits
	hkdUsages, err := s.ListOfframpHKDUsages(ctx)
	if err != nil {
		return data, err
	}
	data.HKDUsages = hkdUsages

	// 7. USDT usages
	usdtUsages, err := s.ListOfframpUSDTUsages(ctx)
	if err != nil {
		return data, err
	}
	data.USDTUsages = usdtUsages

	// 8. Cashback reconciliations
	recons, err := s.ListOfframpReconciliations(ctx)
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
	rows, err := s.queryContext(ctx, offrampChannelSelect+` ORDER BY c.sort_order ASC, c.id ASC`)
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
	res, err := s.execContext(
		ctx,
		`UPDATE offramp_channels
SET code = ?, name = ?, usage_scope = ?, currency = ?, sync_currencies = ?,
    account_id = ?, sort_order = ?, is_active = ?
WHERE id = ?`,
		in.Code, in.Name, string(in.UsageScope), in.Currency, in.SyncCurrencies,
		nullableInt64Arg(in.AccountID), in.SortOrder, in.IsActive, id,
	)
	if err != nil {
		return domain.OfframpChannel{}, mapPGError(err, "渠道标识冲突或关联账户无效")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.OfframpChannel{}, fmt.Errorf("%w: 渠道不存在", domain.ErrNotFound)
	}
	return s.GetOfframpChannelByID(ctx, id)
}

func (s *Store) DeleteOfframpChannel(ctx context.Context, id int64) error {
	res, err := s.execContext(ctx, `DELETE FROM offramp_channels WHERE id = ?`, id)
	if err != nil {
		return mapPGError(err, "无法删除已关联数据的渠道")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: 渠道不存在", domain.ErrNotFound)
	}
	return nil
}

// --- Cashback Rules ---

func (s *Store) ListOfframpCashbackRules(ctx context.Context) ([]domain.OfframpCashbackRule, error) {
	rows, err := s.queryContext(
		ctx,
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
	rows, err := s.queryContext(ctx, `SELECT `+offrampCostPeriodCols+` FROM offramp_cost_periods ORDER BY period_code ASC`)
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
	out, err := scanOfframpCostPeriod(s.queryRowContext(
		ctx,
		`UPDATE offramp_cost_periods
SET period_code = ?, invested_cny = ?, purchased_usdt = ?, manual_out_cost = ?, note = ?, updated_at = NOW()
WHERE id = ?
RETURNING `+offrampCostPeriodCols,
		in.PeriodCode, in.InvestedCNY, in.PurchasedUSDT, nullableStringArg(in.ManualOutCost), in.Note, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: 成本期次不存在", domain.ErrNotFound)
	}
	if err != nil {
		return out, mapPGError(err, "成本期次重复")
	}
	return out, nil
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
	rows, err := s.queryContext(ctx, `SELECT `+offrampBatchCols+` FROM offramp_batches ORDER BY withdrawal_date ASC, batch_code ASC, id ASC`)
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
	out, err := scanOfframpBatch(s.queryRowContext(
		ctx,
		`UPDATE offramp_batches
SET batch_code = ?, withdrawal_date = ?::date, route_source = ?, route_type = ?, record_status = ?,
    platform = ?, start_usdt = ?, cost_period_code = ?, kraken_currency = ?,
    kraken_gross_amount = ?, kraken_trade_fee = ?, kraken_withdraw_fee = ?,
    wise_deposit_amount = ?, wise_arrival_amount = ?, wise_fee = ?,
    effective_pool_date = ?::date, note = ?, updated_at = NOW()
WHERE id = ?
RETURNING `+offrampBatchCols,
		in.BatchCode, in.WithdrawalDate, in.RouteSource, string(in.RouteType), string(in.RecordStatus),
		in.Platform, in.StartUSDT, in.CostPeriodCode, in.KrakenCurrency,
		nullableStringArg(in.KrakenGrossAmount), nullableStringArg(in.KrakenTradeFee), nullableStringArg(in.KrakenWithdrawFee),
		nullableStringArg(in.WiseDepositAmount), nullableStringArg(in.WiseArrivalAmount), nullableStringArg(in.WiseFee),
		nullableStringArg(in.EffectivePoolDate), in.Note, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("%w: 出金批次不存在", domain.ErrNotFound)
	}
	if err != nil {
		return out, mapPGError(err, "出金批次号冲突")
	}
	return out, nil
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
  pinned_batch_code, ledger_tx_count, ledger_synced_at, note, audit_note, created_at, updated_at`

func scanOfframpHKDUsage(row rowScanner) (domain.OfframpHKDUsage, error) {
	var (
		u                                           domain.OfframpHKDUsage
		entryMode, usageType                        string
		usedHKD, spendCNY, fxCNY, lockedRate        sql.NullString
		txCount                                     sql.NullInt64
		syncedAt                                    sql.NullTime
	)
	if err := row.Scan(
		&u.ID, &u.SeqNo, &entryMode, &u.PeriodInput, &usageType, &u.ChannelCode,
		&usedHKD, &spendCNY, &fxCNY, &lockedRate,
		&u.PinnedBatchCode, &txCount, &syncedAt, &u.Note, &u.AuditNote, &u.CreatedAt, &u.UpdatedAt,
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
	u.PinnedSplits = []domain.OfframpHKDPinnedSplit{}
	return u, nil
}

func (s *Store) ListOfframpHKDUsages(ctx context.Context) ([]domain.OfframpHKDUsage, error) {
	rows, err := s.queryContext(ctx, `SELECT `+offrampHKDUsageCols+` FROM offramp_hkd_usages ORDER BY seq_no ASC, id ASC`)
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

	splitRows, err := s.queryContext(
		ctx,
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
  locked_cashback_rate::text, ledger_tx_count, ledger_synced_at, note, created_at, updated_at`

func scanOfframpUSDTUsage(row rowScanner) (domain.OfframpUSDTUsage, error) {
	var (
		u          domain.OfframpUSDTUsage
		lockedRate sql.NullString
		txCount    sql.NullInt64
		syncedAt   sql.NullTime
	)
	if err := row.Scan(
		&u.ID, &u.SeqNo, &u.PeriodInput, &u.ChannelCode, &u.SpendCNY, &u.GrossUSDC,
		&lockedRate, &txCount, &syncedAt, &u.Note, &u.CreatedAt, &u.UpdatedAt,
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
	return u, nil
}

func (s *Store) ListOfframpUSDTUsages(ctx context.Context) ([]domain.OfframpUSDTUsage, error) {
	rows, err := s.queryContext(ctx, `SELECT `+offrampUSDTUsageCols+` FROM offramp_usdt_usages ORDER BY seq_no ASC, id ASC`)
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
  redeemed_token_qty::text, note, created_at, updated_at`

func scanOfframpRecon(row rowScanner) (domain.OfframpCashbackReconciliation, error) {
	var (
		r     domain.OfframpCashbackReconciliation
		token sql.NullString
	)
	if err := row.Scan(
		&r.ID, &r.ChannelCode, &r.ReconcileDate,
		&r.AppTotalCashbackUSD, &r.RedeemedUSDC, &r.UnredeemedUSD,
		&token, &r.Note, &r.CreatedAt, &r.UpdatedAt,
	); err != nil {
		return r, err
	}
	r.RedeemedTokenQty = nullStrPtr(token)
	return r, nil
}

func (s *Store) ListOfframpReconciliations(ctx context.Context) ([]domain.OfframpCashbackReconciliation, error) {
	rows, err := s.queryContext(ctx, `SELECT `+offrampReconCols+` FROM offramp_cashback_reconciliations ORDER BY reconcile_date ASC, id ASC`)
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
	IncludeTrips       bool
	ExpectedCurrencies []string
	ForeignMaxScale    int
}

func (s *Store) PreviewOfframpLedgerSync(ctx context.Context, p OfframpLedgerSyncParams) (domain.OfframpLedgerSyncPreview, error) {
	expectedSet := make(map[string]bool, len(p.ExpectedCurrencies))
	for _, c := range p.ExpectedCurrencies {
		if cu := strings.ToUpper(strings.TrimSpace(c)); cu != "" {
			expectedSet[cu] = true
		}
	}

	type rawItem struct {
		ts   time.Time
		item domain.OfframpLedgerSyncItem
	}
	var rawItems []rawItem

	// 1. Main ledger expenses (exclude trip_settlement so trip expenses are never double-counted)
	txRows, err := s.queryContext(
		ctx,
		`SELECT t.id, t.occurred_at, c.name, c.emoji, t.amount_cny::text,
  t.foreign_amount::text, t.foreign_currency, t.note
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
			id              int64
			occurredAt      time.Time
			catName, emoji  string
			amtCNY, note    string
			fAmt, fCur      sql.NullString
		)
		if err := txRows.Scan(&id, &occurredAt, &catName, &emoji, &amtCNY, &fAmt, &fCur, &note); err != nil {
			return domain.OfframpLedgerSyncPreview{}, err
		}
		rawItems = append(rawItems, rawItem{
			ts: occurredAt,
			item: domain.OfframpLedgerSyncItem{
				Source:          "transaction",
				ID:              id,
				OccurredAt:      occurredAt.UTC().Format(time.RFC3339),
				CategoryName:    catName,
				CategoryEmoji:   emoji,
				AmountCNY:       amtCNY,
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
  te.amount_cny::text, te.foreign_amount::text, te.foreign_currency, te.note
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
				id, tripID            int64
				tripName              string
				occurredAt            time.Time
				catName, emoji        string
				amtCNY, note          string
				fAmt, fCur            sql.NullString
			)
			if err := tripRows.Scan(&id, &tripID, &tripName, &occurredAt, &catName, &emoji, &amtCNY, &fAmt, &fCur, &note); err != nil {
				return domain.OfframpLedgerSyncPreview{}, err
			}
			tid := tripID
			rawItems = append(rawItems, rawItem{
				ts: occurredAt,
				item: domain.OfframpLedgerSyncItem{
					Source:          "trip_expense",
					ID:              id,
					OccurredAt:      occurredAt.UTC().Format(time.RFC3339),
					TripID:          &tid,
					TripName:        tripName,
					CategoryName:    catName,
					CategoryEmoji:   emoji,
					AmountCNY:       amtCNY,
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

	preview := domain.OfframpLedgerSyncPreview{
		ChannelCode:        p.ChannelCode,
		AccountID:          p.AccountID,
		AccountName:        p.AccountName,
		StartDate:          p.StartDate,
		EndDate:            p.EndDate,
		IncludeTrips:       p.IncludeTrips,
		ExpectedCurrencies: p.ExpectedCurrencies,
		Items:              []domain.OfframpLedgerSyncItem{},
		UnmatchedItems:     []domain.OfframpLedgerSyncItem{},
	}

	matchedCNY := new(big.Rat)
	matchedForeign := new(big.Rat)
	unmatchedCNY := new(big.Rat)

	for _, r := range rawItems {
		it := r.item
		cnyRat, _ := new(big.Rat).SetString(it.AmountCNY)
		if cnyRat == nil {
			cnyRat = new(big.Rat)
		}

		matched := false
		var foreignRat *big.Rat
		if it.ForeignAmount != nil && it.ForeignCurrency != nil {
			cur := strings.ToUpper(strings.TrimSpace(*it.ForeignCurrency))
			if len(expectedSet) == 0 || expectedSet[cur] {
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
			matchedCNY.Add(matchedCNY, cnyRat)
			matchedForeign.Add(matchedForeign, foreignRat)
		} else {
			preview.UnmatchedItems = append(preview.UnmatchedItems, it)
			preview.UnmatchedCount++
			unmatchedCNY.Add(unmatchedCNY, cnyRat)
		}
	}

	scale := p.ForeignMaxScale
	if scale <= 0 {
		scale = 2
	}
	preview.MatchedCNYTotal = formatRatFixedStore(matchedCNY, 2)
	preview.MatchedForeignTotal = formatRatTrimmedStore(matchedForeign, 2, scale)
	preview.UnmatchedCNYTotal = formatRatFixedStore(unmatchedCNY, 2)
	return preview, nil
}

// --- Atomic Bulk Import ---

type OfframpBulkImportPayload struct {
	ReplaceExisting           bool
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

func (s *Store) ImportOfframpData(ctx context.Context, payload OfframpBulkImportPayload) (OfframpImportCounts, error) {
	var counts OfframpImportCounts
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

		for _, u := range payload.HKDUsages {
			seqNo := 0
			if u.SeqNo != nil && *u.SeqNo > 0 {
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
  pinned_batch_code, ledger_tx_count, note, audit_note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (seq_no) DO UPDATE
  SET entry_mode = EXCLUDED.entry_mode,
      period_input = EXCLUDED.period_input,
      usage_type = EXCLUDED.usage_type,
      channel_code = EXCLUDED.channel_code,
      used_hkd = EXCLUDED.used_hkd,
      spend_cny = EXCLUDED.spend_cny,
      fx_received_cny = EXCLUDED.fx_received_cny,
      locked_cashback_rate = EXCLUDED.locked_cashback_rate,
      pinned_batch_code = EXCLUDED.pinned_batch_code,
      ledger_tx_count = EXCLUDED.ledger_tx_count,
      note = EXCLUDED.note,
      audit_note = EXCLUDED.audit_note,
      updated_at = NOW()
RETURNING id`,
				seqNo, string(u.EntryMode), u.PeriodInput, string(u.UsageType), u.ChannelCode,
				nullableStringArg(u.UsedHKD), nullableStringArg(u.SpendCNY), nullableStringArg(u.FXReceivedCNY),
				nullableStringArg(u.LockedCashbackRate), u.PinnedBatchCode, nullableIntArg(u.LedgerTxCount),
				u.Note, u.AuditNote,
			).Scan(&usageID); err != nil {
				return mapPGError(err, "导入 HKD 去向失败")
			}
			if _, err := replacePinnedSplitsTx(ctx, tx, usageID, u.PinnedSplits); err != nil {
				return err
			}
			counts.HKDUsages++
		}

		for _, u := range payload.USDTUsages {
			seqNo := 0
			if u.SeqNo != nil && *u.SeqNo > 0 {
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
  locked_cashback_rate, ledger_tx_count, note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (seq_no) DO UPDATE
  SET period_input = EXCLUDED.period_input,
      channel_code = EXCLUDED.channel_code,
      spend_cny = EXCLUDED.spend_cny,
      gross_usdc = EXCLUDED.gross_usdc,
      locked_cashback_rate = EXCLUDED.locked_cashback_rate,
      ledger_tx_count = EXCLUDED.ledger_tx_count,
      note = EXCLUDED.note,
      updated_at = NOW()`,
				seqNo, u.PeriodInput, u.ChannelCode, u.SpendCNY, u.GrossUSDC,
				nullableStringArg(u.LockedCashbackRate), nullableIntArg(u.LedgerTxCount), u.Note,
			); err != nil {
				return mapPGError(err, "导入 USDT 去向失败")
			}
			counts.USDTUsages++
		}

		for _, rec := range payload.Reconciliations {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO offramp_cashback_reconciliations (
  channel_code, reconcile_date, app_total_cashback_usd, redeemed_usdc, unredeemed_usd, redeemed_token_qty, note
) VALUES ($1, $2::date, $3, $4, $5, $6, $7)`,
				rec.ChannelCode, rec.ReconcileDate, rec.AppTotalCashbackUSD, rec.RedeemedUSDC, rec.UnredeemedUSD,
				nullableStringArg(rec.RedeemedTokenQty), rec.Note,
			); err != nil {
				return mapPGError(err, "导入返现核对记录失败")
			}
			counts.Reconciliations++
		}

		return nil
	})
	return counts, err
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
