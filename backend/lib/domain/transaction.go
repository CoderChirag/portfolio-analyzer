package domain

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/utils"
	"database/sql/driver"
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

// Limits mirror the transactions table's DECIMAL(precision, scale) columns.
const (
	txnQuantityPrecision, txnQuantityScale = 20, 6
	txnAmountPrecision, txnAmountScale     = 20, 4
	txnPricePrecision, txnPriceScale       = 20, 6
)

type Currency string

func (c Currency) Value() (driver.Value, error) {
	return string(c), nil
}

func (c Currency) IsValid() bool {
	switch c {
	case CurrencyINR:
		return true
	}
	return false
}

const (
	CurrencyINR     Currency = "INR"
	DefaultCurrency Currency = CurrencyINR
)

// marketLocation is the exchange calendar's time zone; trade_date is a date in it.
var IndianMarketLocation = time.FixedZone("IST", 5*60*60+30*60)

func TradeDateOf(executedAt time.Time) time.Time {
	return utils.DateOnly(executedAt.In(IndianMarketLocation))
}

var (
	ErrTxnUserRequired       = errors.New("user is required")
	ErrTxnSourceRequired     = errors.New("data source is required")
	ErrTxnInstrumentRequired = errors.New("instrument is required")
	ErrTxnTypeRequired       = errors.New("transaction type is required")
	ErrTxnTradeDateRequired  = errors.New("trade date is required")
	ErrTxnTradeDateMismatch  = errors.New("trade date must be the Indian calendar date of the execution time")
	ErrTxnQuantityInvalid    = errors.New("quantity must be positive with at most 14 integer and 6 decimal digits")
	ErrTxnAmountInvalid      = errors.New("amount must be positive with at most 16 integer and 4 decimal digits")
	ErrTxnPriceInvalid       = errors.New("price must be positive with at most 14 integer and 6 decimal digits")
	ErrTxnImportInvalid      = errors.New("import id is invalid")

	ErrCurrencyInvalid    = errors.New("currency not supported")
	ErrExecutedAtRequired = errors.New("execution time required")

	ErrDuplicateTransaction = errors.New("duplicate transaction")
)

// Transaction is one row of the core ledger, common to every asset class.
type Transaction struct {
	ID                ID
	UserID            ID
	DataSourceID      DataSourceID
	InstrumentID      ID
	TransactionTypeID TransactionTypeID
	ImportID          ID
	TradeDate         time.Time
	ExecutedAt        time.Time
	Quantity          decimal.Decimal
	Amount            decimal.Decimal
	Price             decimal.Decimal
	Currency          Currency
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// TransactionParams uses named fields so same-typed values can't be swapped by position.
type TransactionParams struct {
	UserID          ID
	DataSourceID    DataSourceID
	Instrument      *Instrument
	TransactionType TransactionType // from the lookup registry
	ImportID        ID              // the upload that produced it; nil for manual entries
	TradeDate       time.Time       // only the year, month and day are used
	ExecutedAt      time.Time       // any time zone; stored as UTC
	Quantity        decimal.Decimal
	Amount          decimal.Decimal
	Price           decimal.Decimal
	Currency        Currency // empty means DefaultCurrency
}

// NewTransaction normalizes and validates input and assigns a fresh ID.
// On failure it returns apperr.ValidationError listing every invalid field.
func NewTransaction(p *TransactionParams) (*Transaction, error) {
	if p.Instrument == nil {
		var errs apperr.ValidationError
		errs.Add("instrument", ErrTxnInstrumentRequired)
		return nil, errs.Err()
	}

	t := &Transaction{
		ID:                NewID(),
		UserID:            p.UserID,
		DataSourceID:      p.DataSourceID,
		InstrumentID:      p.Instrument.ID,
		TransactionTypeID: p.TransactionType.ID,
		ImportID:          p.ImportID,
		TradeDate:         utils.DateOnly(p.TradeDate),
		Quantity:          p.Quantity,
		Amount:            p.Amount,
		Price:             p.Price,
		Currency:          p.Currency,
	}
	if t.Currency == "" {
		t.Currency = DefaultCurrency
	}
	// DATETIME(3) keeps milliseconds; truncate so the struct matches what is stored.
	t.ExecutedAt = p.ExecutedAt.UTC().Truncate(time.Millisecond)

	if err := t.Validate(p.TransactionType); err != nil {
		return nil, err
	}

	return t, nil
}

// Validate mirrors the table's CHECK constraints and column limits.
func (t *Transaction) Validate(tt TransactionType) error {
	var errs apperr.ValidationError

	if t.UserID.IsZero() {
		errs.Add("user", ErrTxnUserRequired)
	}

	if t.DataSourceID.IsZero() {
		errs.Add("dataSource", ErrTxnSourceRequired)
	}

	if t.InstrumentID.IsZero() {
		errs.Add("instrument", ErrTxnInstrumentRequired)
	}

	if t.TransactionTypeID.IsZero() || tt.Code.IsEmpty() || tt.ID != t.TransactionTypeID {
		errs.Add("transactionType", ErrTxnTypeRequired)
	}

	if t.ImportID.IsZero() {
		errs.Add("import", ErrTxnImportInvalid)
	}

	switch {
	case t.TradeDate.IsZero():
		errs.Add("tradeDate", ErrTxnTradeDateRequired)
	case !TradeDateOf(t.ExecutedAt).Equal(t.TradeDate):
		errs.Add("tradeDate", ErrTxnTradeDateMismatch)
	}

	if err := validateTxnQty(t.Quantity); err != nil {
		errs.Add("quantity", err)
	}

	if err := validateTxnAmount(t.Amount); err != nil {
		errs.Add("amount", err)
	}

	if !t.Price.IsZero() {
		if err := validateTxnPrice(t.Price); err != nil {
			errs.Add("price", err)
		}
	}

	if !t.Currency.IsValid() {
		errs.Add("currency", ErrCurrencyInvalid)
	}

	return errs.Err()
}

func validateTxnQty(qty decimal.Decimal) error {
	if !utils.FitsDecimal(qty, txnQuantityPrecision, txnQuantityScale) {
		return ErrTxnQuantityInvalid
	}
	return nil
}

func validateTxnAmount(amount decimal.Decimal) error {
	if !utils.FitsDecimal(amount, txnAmountPrecision, txnAmountScale) {
		return ErrTxnAmountInvalid
	}
	return nil
}

func validateTxnPrice(price decimal.Decimal) error {
	if !utils.FitsDecimal(price, txnPricePrecision, txnPriceScale) {
		return ErrTxnPriceInvalid
	}
	return nil
}
