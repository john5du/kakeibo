package store

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"kakeibo/backend/internal/domain"
)

func mapPGError(err error, conflictMsg string) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505": // unique_violation
		if conflictMsg != "" {
			return fmt.Errorf("%w: %s", domain.ErrConflict, conflictMsg)
		}
		return fmt.Errorf("%w: duplicate record", domain.ErrConflict)
	case "23503": // foreign_key_violation
		if conflictMsg != "" {
			return fmt.Errorf("%w: %s", domain.ErrConflict, conflictMsg)
		}
		return fmt.Errorf("%w: referenced record constraint violation", domain.ErrConflict)
	case "23514": // check_violation
		return fmt.Errorf("%w: %s", domain.ErrBadRequest, pgErr.Message)
	case "22003": // numeric_value_out_of_range
		return fmt.Errorf("%w: 数值超出允许范围", domain.ErrBadRequest)
	default:
		return err
	}
}

func isPGUniqueConstraint(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "23505" && pgErr.ConstraintName == constraintName
}
