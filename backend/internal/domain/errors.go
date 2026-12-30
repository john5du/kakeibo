package domain

import "errors"

var (
	ErrNotFound             = errors.New("not found")
	ErrConflict             = errors.New("conflict")
	ErrBadRequest           = errors.New("bad request")
	ErrProtectedTransaction = errors.New("trip settlement transaction cannot be modified directly")
)
