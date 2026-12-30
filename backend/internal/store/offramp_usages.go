package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
)

const (
	hkdSeqLockKey  = "/kakeibo/offramp-hkd-seq"
	usdtSeqLockKey = "/kakeibo/offramp-usdt-seq"
)

func lockOfframpSeqTx(ctx context.Context, tx *sql.Tx, key string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(current_schema() || $1, 0))`, key)
	return err
}

// --- HKD Usages ---

const offrampHKDUsageCols = `id, seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd::text, spend_cny::text, fee_cny::text, fx_received_cny::text, locked_cashback_rate::text,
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
		&usedHKD, &spendCNY, &u.FeeCNY, &fxCNY, &lockedRate,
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
	FeeCNY             string
	FXReceivedCNY      *string
	LockedCashbackRate *string
	PinnedBatchCode    string
	PinnedSplits       []OfframpHKDPinnedSplitInput
	LedgerTxCount      *int
	MarkLedgerSynced   bool
	Note               string
	AuditNote          string
}

func insertOfframpHKDUsageTx(ctx context.Context, tx *sql.Tx, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	var out domain.OfframpHKDUsage
	seqNo := 0
	if in.SeqNo != nil && *in.SeqNo > 0 {
		seqNo = *in.SeqNo
	} else {
		if err := lockOfframpSeqTx(ctx, tx, hkdSeqLockKey); err != nil {
			return out, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_hkd_usages`).Scan(&seqNo); err != nil {
			return out, err
		}
	}
	var syncedAt any
	if in.MarkLedgerSynced {
		syncedAt = time.Now().UTC()
	}
	feeCNY := normalizedUsageFeeCNY(in.FeeCNY)
	var err error
	out, err = scanOfframpHKDUsage(tx.QueryRowContext(
		ctx,
		`INSERT INTO offramp_hkd_usages (
  seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd, spend_cny, fee_cny, fx_received_cny, locked_cashback_rate,
  pinned_batch_code, ledger_tx_count, ledger_synced_at, note, audit_note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING `+offrampHKDUsageCols,
		seqNo, string(in.EntryMode), in.PeriodInput, string(in.UsageType), in.ChannelCode,
		nullableStringArg(in.UsedHKD), nullableStringArg(in.SpendCNY), feeCNY, nullableStringArg(in.FXReceivedCNY),
		nullableStringArg(in.LockedCashbackRate), in.PinnedBatchCode, nullableIntArg(in.LedgerTxCount),
		syncedAt, in.Note, in.AuditNote,
	))
	if err != nil {
		return out, mapPGError(err, "HKD 去向流水号冲突")
	}
	splits, err := replacePinnedSplitsTx(ctx, tx, out.ID, in.PinnedSplits)
	if err != nil {
		return out, err
	}
	out.PinnedSplits = splits
	return out, nil
}

func (s *Store) CreateOfframpHKDUsage(ctx context.Context, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	var out domain.OfframpHKDUsage
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = insertOfframpHKDUsageTx(ctx, tx, in)
		return err
	})
	return out, err
}

func (s *Store) BatchCreateOfframpHKDUsages(ctx context.Context, inputs []OfframpHKDUsageInput) ([]domain.OfframpHKDUsage, error) {
	out := make([]domain.OfframpHKDUsage, 0, len(inputs))
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		for _, in := range inputs {
			created, err := insertOfframpHKDUsageTx(ctx, tx, in)
			if err != nil {
				return err
			}
			out = append(out, created)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) UpdateOfframpHKDUsage(ctx context.Context, id int64, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	var out domain.OfframpHKDUsage
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var syncedAtSQL string
		feeCNY := normalizedUsageFeeCNY(in.FeeCNY)
		args := []any{
			string(in.EntryMode), in.PeriodInput, string(in.UsageType), in.ChannelCode,
			nullableStringArg(in.UsedHKD), nullableStringArg(in.SpendCNY), feeCNY, nullableStringArg(in.FXReceivedCNY),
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
    used_hkd = $5, spend_cny = $6, fee_cny = $7, fx_received_cny = $8, locked_cashback_rate = $9,
    pinned_batch_code = $10, ledger_tx_count = $11, ledger_synced_at = %s,
    note = $12, audit_note = $13, seq_no = $14, updated_at = NOW()
WHERE id = $15
RETURNING `+offrampHKDUsageCols, syncedAtSQL)
		} else {
			args = append(args, id)
			query = fmt.Sprintf(`UPDATE offramp_hkd_usages
SET entry_mode = $1, period_input = $2, usage_type = $3, channel_code = $4,
    used_hkd = $5, spend_cny = $6, fee_cny = $7, fx_received_cny = $8, locked_cashback_rate = $9,
    pinned_batch_code = $10, ledger_tx_count = $11, ledger_synced_at = %s,
    note = $12, audit_note = $13, updated_at = NOW()
WHERE id = $14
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

const offrampUSDTUsageCols = `id, seq_no, period_input, channel_code, spend_cny::text, fee_cny::text, gross_usdc::text,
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
		&u.ID, &u.SeqNo, &u.PeriodInput, &u.ChannelCode, &u.SpendCNY, &u.FeeCNY, &u.GrossUSDC,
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
	FeeCNY             string
	GrossUSDC          string
	LockedCashbackRate *string
	LedgerTxCount      *int
	MarkLedgerSynced   bool
	Note               string
}

func insertOfframpUSDTUsageTx(ctx context.Context, tx *sql.Tx, in OfframpUSDTUsageInput) (domain.OfframpUSDTUsage, error) {
	var out domain.OfframpUSDTUsage
	seqNo := 0
	if in.SeqNo != nil && *in.SeqNo > 0 {
		seqNo = *in.SeqNo
	} else {
		if err := lockOfframpSeqTx(ctx, tx, usdtSeqLockKey); err != nil {
			return out, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM offramp_usdt_usages`).Scan(&seqNo); err != nil {
			return out, err
		}
	}
	var syncedAt any
	if in.MarkLedgerSynced {
		syncedAt = time.Now().UTC()
	}
	feeCNY := normalizedUsageFeeCNY(in.FeeCNY)
	var err error
	out, err = scanOfframpUSDTUsage(tx.QueryRowContext(
		ctx,
		`INSERT INTO offramp_usdt_usages (
  seq_no, period_input, channel_code, spend_cny, fee_cny, gross_usdc,
  locked_cashback_rate, ledger_tx_count, ledger_synced_at, note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING `+offrampUSDTUsageCols,
		seqNo, in.PeriodInput, in.ChannelCode, in.SpendCNY, feeCNY, in.GrossUSDC,
		nullableStringArg(in.LockedCashbackRate), nullableIntArg(in.LedgerTxCount), syncedAt, in.Note,
	))
	if err != nil {
		return out, mapPGError(err, "USDT 去向流水号冲突")
	}
	return out, nil
}

func (s *Store) CreateOfframpUSDTUsage(ctx context.Context, in OfframpUSDTUsageInput) (domain.OfframpUSDTUsage, error) {
	var out domain.OfframpUSDTUsage
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = insertOfframpUSDTUsageTx(ctx, tx, in)
		return err
	})
	return out, err
}

func (s *Store) BatchCreateOfframpUSDTUsages(ctx context.Context, inputs []OfframpUSDTUsageInput) ([]domain.OfframpUSDTUsage, error) {
	out := make([]domain.OfframpUSDTUsage, 0, len(inputs))
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		for _, in := range inputs {
			created, err := insertOfframpUSDTUsageTx(ctx, tx, in)
			if err != nil {
				return err
			}
			out = append(out, created)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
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
	feeCNY := normalizedUsageFeeCNY(in.FeeCNY)
	if in.SeqNo != nil && *in.SeqNo > 0 {
		out, err = scanOfframpUSDTUsage(s.queryRowContext(
			ctx,
			fmt.Sprintf(`UPDATE offramp_usdt_usages
SET period_input = ?, channel_code = ?, spend_cny = ?, fee_cny = ?, gross_usdc = ?,
    locked_cashback_rate = ?, ledger_tx_count = ?, ledger_synced_at = %s,
    note = ?, seq_no = ?, updated_at = NOW()
WHERE id = ?
RETURNING `+offrampUSDTUsageCols, syncedExpr),
			in.PeriodInput, in.ChannelCode, in.SpendCNY, feeCNY, in.GrossUSDC,
			nullableStringArg(in.LockedCashbackRate), nullableIntArg(in.LedgerTxCount),
			in.Note, *in.SeqNo, id,
		))
	} else {
		out, err = scanOfframpUSDTUsage(s.queryRowContext(
			ctx,
			fmt.Sprintf(`UPDATE offramp_usdt_usages
SET period_input = ?, channel_code = ?, spend_cny = ?, fee_cny = ?, gross_usdc = ?,
    locked_cashback_rate = ?, ledger_tx_count = ?, ledger_synced_at = %s,
    note = ?, updated_at = NOW()
WHERE id = ?
RETURNING `+offrampUSDTUsageCols, syncedExpr),
			in.PeriodInput, in.ChannelCode, in.SpendCNY, feeCNY, in.GrossUSDC,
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
