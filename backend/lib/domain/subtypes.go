package domain

import (
	"coderchirag/folio-tracker/lib/apperr"
	"errors"
)

var (
	ErrIDRequired = errors.New("id required")
)

type IDAndUserID struct {
	ID     ID
	UserID ID
}

func (i *IDAndUserID) Validate() error {
	var errs apperr.ValidationError
	if i.ID.IsZero() {
		errs.Add("id", ErrIDRequired)
	}

	if i.UserID.IsZero() {
		errs.Add("userId", ErrUserIDRequired)
	}

	return errs.Err()
}

type LimitAndOffset struct {
	Limit  int
	Offset int
}
