package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
)

// Only these fixed table names are used in the shared sequence and import queries.
type usageTable struct {
	name, lockKey string
}

var (
	hkdUsageTable  = usageTable{"offramp_hkd_usages", "/kakeibo/offramp-hkd-seq"}
	usdtUsageTable = usageTable{"offramp_usdt_usages", "/kakeibo/offramp-usdt-seq"}
)

func (table usageTable) lock(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(current_schema() || $1, 0))`, table.lockKey)
	return err
}

func (table usageTable) nextSeq(ctx context.Context, tx *sql.Tx) (int, error) {
	var seq int
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq_no), 0) + 1 FROM `+table.name).Scan(&seq)
	return seq, err
}

// An insert-only batch holds the table's sequence lock for the whole transaction.
// Read MAX once, then advance past any explicitly assigned numbers.
type usageBatch struct {
	tx    *sql.Tx
	table usageTable
	next  int
}

func (b *usageBatch) assignSeq(ctx context.Context, requested *int) (int, error) {
	if requested != nil && *requested > 0 {
		if b.next > 0 {
			b.next = max(b.next, *requested+1)
		}
		return *requested, nil
	}
	if b.next == 0 {
		next, err := b.table.nextSeq(ctx, b.tx)
		if err != nil {
			return 0, err
		}
		b.next = next
	}
	seq := b.next
	b.next++
	return seq, nil
}

func insertUsageBatch[Input, Usage any](ctx context.Context, s *Store, table usageTable, inputs []Input,
	insert func(context.Context, *usageBatch, Input) (Usage, error),
) ([]Usage, error) {
	out := make([]Usage, 0, len(inputs))
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := table.lock(ctx, tx); err != nil {
			return err
		}
		batch := usageBatch{tx: tx, table: table}
		for _, in := range inputs {
			created, err := insert(ctx, &batch, in)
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

func ledgerSyncTime(markSynced bool) *time.Time {
	if !markSynced {
		return nil
	}
	return new(time.Now().UTC())
}

// --- HKD Usages ---

const offrampHKDUsageCols = `id, seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd::text, spend_cny::text, fee_cny::text, fx_received_cny::text, locked_cashback_rate::text,
  pinned_batch_code, ledger_tx_count, ledger_synced_at, import_source, import_key, note, audit_note, created_at, updated_at`

func scanOfframpHKDUsage(row rowScanner) (domain.OfframpHKDUsage, error) {
	var u domain.OfframpHKDUsage
	err := row.Scan(
		&u.ID, &u.SeqNo, &u.EntryMode, &u.PeriodInput, &u.UsageType, &u.ChannelCode,
		&u.UsedHKD, &u.SpendCNY, &u.FeeCNY, &u.FXReceivedCNY, &u.LockedCashbackRate,
		&u.PinnedBatchCode, &u.LedgerTxCount, &u.LedgerSyncedAt, &u.ImportSource, &u.ImportKey,
		&u.Note, &u.AuditNote, &u.CreatedAt, &u.UpdatedAt,
	)
	u.PinnedSplits = []domain.OfframpHKDPinnedSplit{}
	return u, err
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

	if len(items) == 0 {
		return items, nil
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

func insertOfframpHKDUsageTx(ctx context.Context, batch *usageBatch, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	var out domain.OfframpHKDUsage
	seqNo, err := batch.assignSeq(ctx, in.SeqNo)
	if err != nil {
		return out, err
	}
	out, err = scanOfframpHKDUsage(batch.tx.QueryRowContext(
		ctx,
		`INSERT INTO offramp_hkd_usages (
  seq_no, entry_mode, period_input, usage_type, channel_code,
  used_hkd, spend_cny, fee_cny, fx_received_cny, locked_cashback_rate,
  pinned_batch_code, ledger_tx_count, ledger_synced_at, note, audit_note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING `+offrampHKDUsageCols,
		seqNo, string(in.EntryMode), in.PeriodInput, string(in.UsageType), in.ChannelCode,
		nullableStringArg(in.UsedHKD), nullableStringArg(in.SpendCNY), defaultZeroCNY(in.FeeCNY), nullableStringArg(in.FXReceivedCNY),
		nullableStringArg(in.LockedCashbackRate), in.PinnedBatchCode, in.LedgerTxCount,
		ledgerSyncTime(in.MarkLedgerSynced), in.Note, in.AuditNote,
	))
	if err != nil {
		return out, mapPGError(err, "HKD 去向流水号冲突")
	}
	splits, err := insertPinnedSplitsTx(ctx, batch.tx, out.ID, in.PinnedSplits)
	if err != nil {
		return out, err
	}
	out.PinnedSplits = splits
	return out, nil
}

func (s *Store) CreateOfframpHKDUsage(ctx context.Context, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	rows, err := s.BatchCreateOfframpHKDUsages(ctx, []OfframpHKDUsageInput{in})
	if err != nil {
		return domain.OfframpHKDUsage{}, err
	}
	return rows[0], nil
}

func (s *Store) BatchCreateOfframpHKDUsages(ctx context.Context, inputs []OfframpHKDUsageInput) ([]domain.OfframpHKDUsage, error) {
	return insertUsageBatch(ctx, s, hkdUsageTable, inputs, insertOfframpHKDUsageTx)
}

func (s *Store) UpdateOfframpHKDUsage(ctx context.Context, id int64, in OfframpHKDUsageInput) (domain.OfframpHKDUsage, error) {
	var out domain.OfframpHKDUsage
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = scanOfframpHKDUsage(tx.QueryRowContext(
			ctx,
			`UPDATE offramp_hkd_usages
SET entry_mode = $1, period_input = $2, usage_type = $3, channel_code = $4,
    used_hkd = $5, spend_cny = $6, fee_cny = $7, fx_received_cny = $8, locked_cashback_rate = $9,
    pinned_batch_code = $10, ledger_tx_count = $11, ledger_synced_at = CASE WHEN $12 THEN NOW() ELSE ledger_synced_at END,
    note = $13, audit_note = $14, seq_no = COALESCE($15, seq_no), updated_at = NOW()
WHERE id = $16
RETURNING `+offrampHKDUsageCols,
			string(in.EntryMode), in.PeriodInput, string(in.UsageType), in.ChannelCode,
			nullableStringArg(in.UsedHKD), nullableStringArg(in.SpendCNY), defaultZeroCNY(in.FeeCNY), nullableStringArg(in.FXReceivedCNY),
			nullableStringArg(in.LockedCashbackRate), in.PinnedBatchCode, in.LedgerTxCount,
			in.MarkLedgerSynced, in.Note, in.AuditNote, nullablePositiveArg(in.SeqNo), id,
		))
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
	return insertPinnedSplitsTx(ctx, tx, usageID, splits)
}

func insertPinnedSplitsTx(ctx context.Context, tx *sql.Tx, usageID int64, splits []OfframpHKDPinnedSplitInput) ([]domain.OfframpHKDPinnedSplit, error) {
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
	var u domain.OfframpUSDTUsage
	err := row.Scan(
		&u.ID, &u.SeqNo, &u.PeriodInput, &u.ChannelCode, &u.SpendCNY, &u.FeeCNY, &u.GrossUSDC,
		&u.LockedCashbackRate, &u.LedgerTxCount, &u.LedgerSyncedAt, &u.ImportSource, &u.ImportKey,
		&u.Note, &u.CreatedAt, &u.UpdatedAt,
	)
	return u, err
}

func listOfframpUSDTUsagesQ(ctx context.Context, q querier) ([]domain.OfframpUSDTUsage, error) {
	rows, err := queryRows(ctx, q, `SELECT `+offrampUSDTUsageCols+` FROM offramp_usdt_usages ORDER BY seq_no ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list offramp usdt usages: %w", err)
	}
	return collectRows(rows, 0, scanOfframpUSDTUsage)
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

func insertOfframpUSDTUsageTx(ctx context.Context, batch *usageBatch, in OfframpUSDTUsageInput) (domain.OfframpUSDTUsage, error) {
	var out domain.OfframpUSDTUsage
	seqNo, err := batch.assignSeq(ctx, in.SeqNo)
	if err != nil {
		return out, err
	}
	out, err = scanOfframpUSDTUsage(batch.tx.QueryRowContext(
		ctx,
		`INSERT INTO offramp_usdt_usages (
  seq_no, period_input, channel_code, spend_cny, fee_cny, gross_usdc,
  locked_cashback_rate, ledger_tx_count, ledger_synced_at, note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING `+offrampUSDTUsageCols,
		seqNo, in.PeriodInput, in.ChannelCode, in.SpendCNY, defaultZeroCNY(in.FeeCNY), in.GrossUSDC,
		nullableStringArg(in.LockedCashbackRate), in.LedgerTxCount, ledgerSyncTime(in.MarkLedgerSynced), in.Note,
	))
	if err != nil {
		return out, mapPGError(err, "USDT 去向流水号冲突")
	}
	return out, nil
}

func (s *Store) CreateOfframpUSDTUsage(ctx context.Context, in OfframpUSDTUsageInput) (domain.OfframpUSDTUsage, error) {
	rows, err := s.BatchCreateOfframpUSDTUsages(ctx, []OfframpUSDTUsageInput{in})
	if err != nil {
		return domain.OfframpUSDTUsage{}, err
	}
	return rows[0], nil
}

func (s *Store) BatchCreateOfframpUSDTUsages(ctx context.Context, inputs []OfframpUSDTUsageInput) ([]domain.OfframpUSDTUsage, error) {
	return insertUsageBatch(ctx, s, usdtUsageTable, inputs, insertOfframpUSDTUsageTx)
}

func (s *Store) UpdateOfframpUSDTUsage(ctx context.Context, id int64, in OfframpUSDTUsageInput) (domain.OfframpUSDTUsage, error) {
	out, err := scanOfframpUSDTUsage(s.queryRowContext(
		ctx,
		`UPDATE offramp_usdt_usages
SET period_input = ?, channel_code = ?, spend_cny = ?, fee_cny = ?, gross_usdc = ?,
    locked_cashback_rate = ?, ledger_tx_count = ?, ledger_synced_at = CASE WHEN ? THEN NOW() ELSE ledger_synced_at END,
    note = ?, seq_no = COALESCE(?, seq_no), updated_at = NOW()
WHERE id = ?
RETURNING `+offrampUSDTUsageCols,
		in.PeriodInput, in.ChannelCode, in.SpendCNY, defaultZeroCNY(in.FeeCNY), in.GrossUSDC,
		nullableStringArg(in.LockedCashbackRate), in.LedgerTxCount,
		in.MarkLedgerSynced, in.Note, nullablePositiveArg(in.SeqNo), id,
	))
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
	var r domain.OfframpCashbackReconciliation
	err := row.Scan(
		&r.ID, &r.ChannelCode, &r.ReconcileDate,
		&r.AppTotalCashbackUSD, &r.RedeemedUSDC, &r.UnredeemedUSD,
		&r.RedeemedTokenQty, &r.ImportSource, &r.ImportKey, &r.Note, &r.CreatedAt, &r.UpdatedAt,
	)
	return r, err
}

func listOfframpReconciliationsQ(ctx context.Context, q querier) ([]domain.OfframpCashbackReconciliation, error) {
	rows, err := queryRows(ctx, q, `SELECT `+offrampReconCols+` FROM offramp_cashback_reconciliations ORDER BY reconcile_date ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list offramp reconciliations: %w", err)
	}
	return collectRows(rows, 0, scanOfframpRecon)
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
