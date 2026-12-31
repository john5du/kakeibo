package store

import (
	"context"
	"database/sql"
	"time"

	"kakeibo/backend/internal/domain"
)

func (s *Store) ExportFullBackup(ctx context.Context, versionStr string, timezone string, loc *time.Location) (domain.FullBackupExport, error) {
	var out domain.FullBackupExport
	err := s.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		settings, err := getSettingsQ(ctx, tx, loc)
		if err != nil {
			return err
		}
		categories, err := listCategories(ctx, tx, "", true)
		if err != nil {
			return err
		}
		accounts, err := listAccounts(ctx, tx, true)
		if err != nil {
			return err
		}

		tripRows, err := queryRows(ctx, tx, tripSelect+` ORDER BY tr.id ASC`)
		if err != nil {
			return err
		}
		trips, err := collectRows(tripRows, 16, func(row rowScanner) (domain.Trip, error) {
			return scanTrip(row)
		})
		if err != nil {
			return err
		}

		expRows, err := queryRows(ctx, tx, tripExpenseSelectColumns+` ORDER BY e.trip_id ASC, e.occurred_at ASC, e.id ASC`)
		if err != nil {
			return err
		}
		tripExpenses, err := collectRows(expRows, 64, scanTripExpense)
		if err != nil {
			return err
		}

		transactions, err := listAllTransactionsForExportQ(ctx, tx, domain.TransactionFilter{}, time.UTC)
		if err != nil {
			return err
		}
		rules, err := listRecurringRulesQ(ctx, tx, loc)
		if err != nil {
			return err
		}
		offrampRaw, err := loadOfframpRawData(ctx, tx)
		if err != nil {
			return err
		}

		out = domain.FullBackupExport{
			ExportedAt:     time.Now().UTC(),
			Version:        versionStr,
			Timezone:       timezone,
			Settings:       settings,
			Categories:     categories,
			Accounts:       accounts,
			Trips:          trips,
			TripExpenses:   tripExpenses,
			Transactions:   transactions,
			RecurringRules: rules,
			Offramp:        offrampRaw,
		}
		return nil
	})
	return out, err
}
