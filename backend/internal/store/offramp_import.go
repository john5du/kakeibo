package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"kakeibo/backend/internal/domain"
)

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
			if err := clearOfframpImportTablesTx(ctx, tx, len(payload.CashbackRules) > 0); err != nil {
				return err
			}
		}
		if err := importOfframpSettingsTx(ctx, tx, payload.MonthlyFXLossAllowanceCNY); err != nil {
			return err
		}
		if err := importOfframpChannelsTx(ctx, tx, payload.Channels); err != nil {
			return err
		}

		var err error
		if counts.CashbackRules, err = importOfframpCashbackRulesTx(ctx, tx, payload.CashbackRules); err != nil {
			return err
		}
		if counts.CostPeriods, err = importOfframpCostPeriodsTx(ctx, tx, payload.CostPeriods); err != nil {
			return err
		}
		if counts.Batches, err = importOfframpBatchesTx(ctx, tx, payload.Batches); err != nil {
			return err
		}

		var conflicts []string
		if len(payload.HKDUsages) > 0 {
			if err := lockOfframpSeqTx(ctx, tx, hkdSeqLockKey); err != nil {
				return err
			}
			var hkdConflicts []string
			counts.HKDUsages, hkdConflicts, err = importOfframpHKDUsagesTx(ctx, tx, importSource, payload.HKDUsages)
			if err != nil {
				return err
			}
			conflicts = append(conflicts, hkdConflicts...)
		}
		if len(payload.USDTUsages) > 0 {
			if err := lockOfframpSeqTx(ctx, tx, usdtSeqLockKey); err != nil {
				return err
			}
			var usdtConflicts []string
			counts.USDTUsages, usdtConflicts, err = importOfframpUSDTUsagesTx(ctx, tx, importSource, payload.USDTUsages)
			if err != nil {
				return err
			}
			conflicts = append(conflicts, usdtConflicts...)
		}
		if len(conflicts) > 0 {
			return fmt.Errorf("%w: 导入存在流水号冲突，已保留原有记录：%s", domain.ErrConflict, strings.Join(conflicts, "；"))
		}

		if counts.Reconciliations, err = importOfframpReconciliationsTx(ctx, tx, importSource, payload.Reconciliations); err != nil {
			return err
		}

		raw, err := loadOfframpRawData(ctx, tx)
		if err != nil {
			return err
		}
		ws = domain.ComputeOfframpWorkspace(raw)

		if len(payload.ExpectedOverview) > 0 {
			checked, mismatches, err := domain.VerifyOfframpExpectedOverview(payload.ExpectedOverview, ws.Overview)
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

func clearOfframpImportTablesTx(ctx context.Context, tx *sql.Tx, clearCashbackRules bool) error {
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
	if clearCashbackRules {
		if _, err := tx.ExecContext(ctx, "DELETE FROM offramp_cashback_rules"); err != nil {
			return fmt.Errorf("clear offramp_cashback_rules: %w", err)
		}
	}
	return nil
}

func importOfframpSettingsTx(ctx context.Context, tx *sql.Tx, allowance *string) error {
	if allowance == nil {
		return nil
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO offramp_settings (id, monthly_fx_loss_allowance_cny, updated_at)
VALUES (1, $1, NOW())
ON CONFLICT (id) DO UPDATE SET monthly_fx_loss_allowance_cny = EXCLUDED.monthly_fx_loss_allowance_cny, updated_at = NOW()`,
		*allowance,
	); err != nil {
		return mapPGError(err, "导入出金参数失败")
	}
	return nil
}

func importOfframpChannelsTx(ctx context.Context, tx *sql.Tx, channels []OfframpChannelImportItem) error {
	accList, err := listAccounts(ctx, tx, true)
	if err != nil {
		return err
	}
	for _, ch := range channels {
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
			return mapOfframpChannelPGError(err, "导入渠道失败")
		}
	}
	return nil
}

func importOfframpCashbackRulesTx(ctx context.Context, tx *sql.Tx, rules []OfframpCashbackRuleInput) (int, error) {
	count := 0
	for _, r := range rules {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO offramp_cashback_rules (channel_code, effective_date, rate, note)
VALUES ($1, $2::date, $3, $4)
ON CONFLICT (channel_code, effective_date) DO UPDATE
  SET rate = EXCLUDED.rate, note = EXCLUDED.note`,
			r.ChannelCode, r.EffectiveDate, r.Rate, r.Note,
		); err != nil {
			return count, mapPGError(err, "导入返现规则失败")
		}
		count++
	}
	return count, nil
}

func importOfframpCostPeriodsTx(ctx context.Context, tx *sql.Tx, periods []OfframpCostPeriodInput) (int, error) {
	count := 0
	for _, cp := range periods {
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
			return count, mapPGError(err, "导入成本期次失败")
		}
		count++
	}
	return count, nil
}

func importOfframpBatchesTx(ctx context.Context, tx *sql.Tx, batches []OfframpBatchInput) (int, error) {
	count := 0
	for _, b := range batches {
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
			return count, mapPGError(err, "导入出金批次失败")
		}
		count++
	}
	return count, nil
}

func resolveUsageImportKey(explicitKey string, prefix string, seqNo *int, autoOcc map[string]int, fpFn func() string) string {
	importKey := strings.TrimSpace(explicitKey)
	if importKey != "" {
		return importKey
	}
	if seqNo != nil && *seqNo > 0 {
		return fmt.Sprintf("%s:seq:%d", prefix, *seqNo)
	}
	fp := fpFn()
	autoOcc[fp]++
	return fmt.Sprintf("%s:auto:%s#%d", prefix, fp, autoOcc[fp])
}

func checkHKDSeqConflictTx(ctx context.Context, tx *sql.Tx, seqNo int, excludeID int64) (string, error) {
	var (
		otherID     int64
		otherPeriod string
		otherSource string
		otherKey    sql.NullString
		err         error
	)
	if excludeID > 0 {
		err = tx.QueryRowContext(
			ctx,
			`SELECT id, period_input, import_source, import_key FROM offramp_hkd_usages WHERE seq_no = $1 AND id <> $2`,
			seqNo, excludeID,
		).Scan(&otherID, &otherPeriod, &otherSource, &otherKey)
	} else {
		err = tx.QueryRowContext(
			ctx,
			`SELECT id, period_input, import_source, import_key FROM offramp_hkd_usages WHERE seq_no = $1`,
			seqNo,
		).Scan(&otherID, &otherPeriod, &otherSource, &otherKey)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"HKD去向 seqNo=%d 与现有记录 HK-%04d（%s，来源:%s）冲突",
		seqNo, seqNo, otherPeriod, describeImportOrigin(otherSource, otherKey),
	), nil
}

func importOfframpHKDUsagesTx(ctx context.Context, tx *sql.Tx, importSource string, items []OfframpHKDUsageInput) (int, []string, error) {
	var conflicts []string
	count := 0
	autoOcc := make(map[string]int)

	for _, u := range items {
		importKey := resolveUsageImportKey(u.ImportKey, "hkd", u.SeqNo, autoOcc, func() string {
			return fingerprintHKDUsage(u)
		})

		var existingID int64
		var existingSeq int
		findErr := tx.QueryRowContext(
			ctx,
			`SELECT id, seq_no FROM offramp_hkd_usages WHERE import_source = $1 AND import_key = $2`,
			importSource, importKey,
		).Scan(&existingID, &existingSeq)
		if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
			return count, conflicts, findErr
		}

		if findErr == nil {
			targetSeq := existingSeq
			if u.SeqNo != nil && *u.SeqNo > 0 && *u.SeqNo != existingSeq {
				msg, err := checkHKDSeqConflictTx(ctx, tx, *u.SeqNo, existingID)
				if err != nil {
					return count, conflicts, err
				}
				if msg != "" {
					conflicts = append(conflicts, msg)
					continue
				}
				targetSeq = *u.SeqNo
			}

			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_hkd_usages
SET seq_no = $1, entry_mode = $2, period_input = $3, usage_type = $4, channel_code = $5,
    used_hkd = $6, spend_cny = $7, fee_cny = $8, fx_received_cny = $9, locked_cashback_rate = $10,
    pinned_batch_code = $11, ledger_tx_count = $12, note = $13, audit_note = $14, updated_at = NOW()
WHERE id = $15`,
				targetSeq, string(u.EntryMode), u.PeriodInput, string(u.UsageType), u.ChannelCode,
				nullableStringArg(u.UsedHKD), nullableStringArg(u.SpendCNY), defaultZeroCNY(u.FeeCNY), nullableStringArg(u.FXReceivedCNY),
				nullableStringArg(u.LockedCashbackRate), u.PinnedBatchCode, u.LedgerTxCount,
				u.Note, u.AuditNote, existingID,
			); err != nil {
				return count, conflicts, mapPGError(err, "更新已导入 HKD 去向失败")
			}
			if _, err := replacePinnedSplitsTx(ctx, tx, existingID, u.PinnedSplits); err != nil {
				return count, conflicts, err
			}
			count++
			continue
		}

		seqNo := 0
		if u.SeqNo != nil && *u.SeqNo > 0 {
			msg, err := checkHKDSeqConflictTx(ctx, tx, *u.SeqNo, 0)
			if err != nil {
				return count, conflicts, err
			}
			if msg != "" {
				conflicts = append(conflicts, msg)
				continue
			}
			seqNo = *u.SeqNo
		} else {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_hkd_usages`).Scan(&seqNo); err != nil {
				return count, conflicts, err
			}
		}

		var usageID int64
		if err := tx.QueryRowContext(
			ctx,
			`INSERT INTO offramp_hkd_usages (
  seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd, spend_cny, fee_cny, fx_received_cny, locked_cashback_rate,
  pinned_batch_code, ledger_tx_count, import_source, import_key, note, audit_note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
RETURNING id`,
			seqNo, string(u.EntryMode), u.PeriodInput, string(u.UsageType), u.ChannelCode,
			nullableStringArg(u.UsedHKD), nullableStringArg(u.SpendCNY), defaultZeroCNY(u.FeeCNY), nullableStringArg(u.FXReceivedCNY),
			nullableStringArg(u.LockedCashbackRate), u.PinnedBatchCode, u.LedgerTxCount,
			importSource, importKey, u.Note, u.AuditNote,
		).Scan(&usageID); err != nil {
			return count, conflicts, mapPGError(err, "导入 HKD 去向失败")
		}
		if _, err := replacePinnedSplitsTx(ctx, tx, usageID, u.PinnedSplits); err != nil {
			return count, conflicts, err
		}
		count++
	}

	return count, conflicts, nil
}

func checkUSDTSeqConflictTx(ctx context.Context, tx *sql.Tx, seqNo int, excludeID int64) (string, error) {
	var (
		otherID     int64
		otherPeriod string
		otherCNY    string
		otherSource string
		otherKey    sql.NullString
		err         error
	)
	if excludeID > 0 {
		err = tx.QueryRowContext(
			ctx,
			`SELECT id, period_input, spend_cny::text, import_source, import_key FROM offramp_usdt_usages WHERE seq_no = $1 AND id <> $2`,
			seqNo, excludeID,
		).Scan(&otherID, &otherPeriod, &otherCNY, &otherSource, &otherKey)
	} else {
		err = tx.QueryRowContext(
			ctx,
			`SELECT id, period_input, spend_cny::text, import_source, import_key FROM offramp_usdt_usages WHERE seq_no = $1`,
			seqNo,
		).Scan(&otherID, &otherPeriod, &otherCNY, &otherSource, &otherKey)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"USDT去向 seqNo=%d 与现有记录 US-%04d（%s，¥%s，来源:%s）冲突",
		seqNo, seqNo, otherPeriod, otherCNY, describeImportOrigin(otherSource, otherKey),
	), nil
}

func importOfframpUSDTUsagesTx(ctx context.Context, tx *sql.Tx, importSource string, items []OfframpUSDTUsageInput) (int, []string, error) {
	var conflicts []string
	count := 0
	autoOcc := make(map[string]int)

	for _, u := range items {
		importKey := resolveUsageImportKey(u.ImportKey, "usdt", u.SeqNo, autoOcc, func() string {
			return fingerprintUSDTUsage(u)
		})

		var existingID int64
		var existingSeq int
		findErr := tx.QueryRowContext(
			ctx,
			`SELECT id, seq_no FROM offramp_usdt_usages WHERE import_source = $1 AND import_key = $2`,
			importSource, importKey,
		).Scan(&existingID, &existingSeq)
		if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
			return count, conflicts, findErr
		}

		if findErr == nil {
			targetSeq := existingSeq
			if u.SeqNo != nil && *u.SeqNo > 0 && *u.SeqNo != existingSeq {
				msg, err := checkUSDTSeqConflictTx(ctx, tx, *u.SeqNo, existingID)
				if err != nil {
					return count, conflicts, err
				}
				if msg != "" {
					conflicts = append(conflicts, msg)
					continue
				}
				targetSeq = *u.SeqNo
			}

			if _, err := tx.ExecContext(
				ctx,
				`UPDATE offramp_usdt_usages
SET seq_no = $1, period_input = $2, channel_code = $3, spend_cny = $4, fee_cny = $5, gross_usdc = $6,
    locked_cashback_rate = $7, ledger_tx_count = $8, note = $9, updated_at = NOW()
WHERE id = $10`,
				targetSeq, u.PeriodInput, u.ChannelCode, u.SpendCNY, defaultZeroCNY(u.FeeCNY), u.GrossUSDC,
				nullableStringArg(u.LockedCashbackRate), u.LedgerTxCount, u.Note, existingID,
			); err != nil {
				return count, conflicts, mapPGError(err, "更新已导入 USDT 去向失败")
			}
			count++
			continue
		}

		seqNo := 0
		if u.SeqNo != nil && *u.SeqNo > 0 {
			msg, err := checkUSDTSeqConflictTx(ctx, tx, *u.SeqNo, 0)
			if err != nil {
				return count, conflicts, err
			}
			if msg != "" {
				conflicts = append(conflicts, msg)
				continue
			}
			seqNo = *u.SeqNo
		} else {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_usdt_usages`).Scan(&seqNo); err != nil {
				return count, conflicts, err
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO offramp_usdt_usages (
  seq_no, period_input, channel_code, spend_cny, fee_cny, gross_usdc,
  locked_cashback_rate, ledger_tx_count, import_source, import_key, note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			seqNo, u.PeriodInput, u.ChannelCode, u.SpendCNY, defaultZeroCNY(u.FeeCNY), u.GrossUSDC,
			nullableStringArg(u.LockedCashbackRate), u.LedgerTxCount,
			importSource, importKey, u.Note,
		); err != nil {
			return count, conflicts, mapPGError(err, "导入 USDT 去向失败")
		}
		count++
	}

	return count, conflicts, nil
}

func importOfframpReconciliationsTx(ctx context.Context, tx *sql.Tx, importSource string, items []OfframpReconciliationInput) (int, error) {
	count := 0
	autoOcc := make(map[string]int)
	for _, rec := range items {
		importKey := strings.TrimSpace(rec.ImportKey)
		if importKey == "" {
			fp := fingerprintReconciliation(rec)
			autoOcc[fp]++
			importKey = fmt.Sprintf("recon:auto:%s#%d", fp, autoOcc[fp])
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
			return count, mapPGError(err, "导入返现核对记录失败")
		}
		count++
	}
	return count, nil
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
	if fee := defaultZeroCNY(u.FeeCNY); fee != "0.00" {
		parts = append(parts, "fee="+fee)
	}
	for _, sp := range u.PinnedSplits {
		parts = append(parts, sp.BatchCode+"="+sp.AllocatedHKD)
	}
	return fingerprintParts(parts...)
}

func fingerprintUSDTUsage(u OfframpUSDTUsageInput) string {
	parts := []string{
		u.PeriodInput, u.ChannelCode, u.SpendCNY, u.GrossUSDC,
		strValOrEmpty(u.LockedCashbackRate), u.Note,
	}
	if fee := defaultZeroCNY(u.FeeCNY); fee != "0.00" {
		parts = append(parts, "fee="+fee)
	}
	return fingerprintParts(parts...)
}

func fingerprintReconciliation(rec OfframpReconciliationInput) string {
	return fingerprintParts(
		rec.ChannelCode, rec.ReconcileDate, rec.AppTotalCashbackUSD,
		rec.RedeemedUSDC, rec.UnredeemedUSD, strValOrEmpty(rec.RedeemedTokenQty), rec.Note,
	)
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
