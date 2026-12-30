package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kakeibo/backend/internal/domain"
)

var errOfframpDryRun = errors.New("offramp dry run rollback")

// LoadOfframpRawData reads all offramp tables within a single REPEATABLE READ
// READ ONLY transaction snapshot so concurrent writes cannot tear the workspace.
func (s *Store) LoadOfframpRawData(ctx context.Context) (domain.OfframpRawData, error) {
	var data domain.OfframpRawData
	err := s.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		var err error
		data, err = loadOfframpRawData(ctx, tx)
		return err
	})
	return data, err
}

func loadOfframpRawData(ctx context.Context, q querier) (domain.OfframpRawData, error) {
	var data domain.OfframpRawData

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

	channels, err := listOfframpChannelsQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.Channels = channels

	rules, err := listOfframpCashbackRulesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.CashbackRules = rules

	periods, err := listOfframpCostPeriodsQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.CostPeriods = periods

	batches, err := listOfframpBatchesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.Batches = batches

	hkdUsages, err := listOfframpHKDUsagesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.HKDUsages = hkdUsages

	usdtUsages, err := listOfframpUSDTUsagesQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.USDTUsages = usdtUsages

	recons, err := listOfframpReconciliationsQ(ctx, q)
	if err != nil {
		return data, err
	}
	data.Reconciliations = recons

	return data, nil
}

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
