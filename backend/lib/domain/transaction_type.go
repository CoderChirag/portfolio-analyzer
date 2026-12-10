package domain

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/lookup"
	"database/sql/driver"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const transactionTypeNameMaxLen = 64

var (
	ErrTransactionTypeIDRequired   = errors.New("asset type id is required")
	ErrTransactionTypeCodeInvalid  = errors.New("asset type code invalid")
	ErrTransactionTypeNameRequired = errors.New("asset type name is required")
	ErrTransactionTypeNameTooLong  = errors.New("asset type name too long")
	ErrTransactionTypeNameInvalid  = errors.New("asset type name invalid")
)

type TransactionTypeID uint16

// IsZero reports whether id is the zero value (never assigned).
func (t TransactionTypeID) IsZero() bool {
	return t == 0
}

func (t TransactionTypeID) Value() (driver.Value, error) {
	return int64(t), nil
}

type TransactionTypeCode string

func (c TransactionTypeCode) IsEmpty() bool {
	return c == ""
}

func (c TransactionTypeCode) Value() (driver.Value, error) {
	return string(c), nil
}

func (c TransactionTypeCode) String() string {
	return string(c)
}

const (
	TxnBuy  TransactionTypeCode = "BUY"
	TxnSell TransactionTypeCode = "SELL"
)

func (c TransactionTypeCode) IsValid() bool {
	switch c {
	case TxnBuy, TxnSell:
		return true
	}
	return false
}

var _ lookup.Entry[TransactionTypeID, TransactionTypeCode] = TransactionType{}

type TransactionType struct {
	ID        TransactionTypeID
	Code      TransactionTypeCode
	Name      string
	Direction int8
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (t TransactionType) Validate() error {
	var errs apperr.ValidationError
	if t.ID.IsZero() {
		errs.Add("id", ErrTransactionTypeIDRequired)
	}

	if !t.Code.IsValid() {
		errs.Add("code", ErrTransactionTypeCodeInvalid)
	}

	if t.Name == "" {
		errs.Add("name", ErrTransactionTypeNameRequired)
	} else if utf8.RuneCountInString(t.Name) > transactionTypeNameMaxLen {
		errs.Add("name", ErrTransactionTypeNameTooLong)
	} else if strings.IndexFunc(t.Name, unicode.IsControl) >= 0 {
		errs.Add("name", ErrTransactionTypeNameInvalid)
	}

	return errs.Err()
}

func (t TransactionType) LookupID() TransactionTypeID {
	return t.ID
}

func (t TransactionType) LookupCode() TransactionTypeCode {
	return t.Code
}
