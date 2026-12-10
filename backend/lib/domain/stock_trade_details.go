package domain

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/utils"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Limits mirror the stock_trade_details table columns.
const exchangeOrderIDMaxLen = 32 // VARCHAR(32) ascii

var (
	ErrStockTradeTransactionRequired = errors.New("transaction is required")
	ErrStockTradeAssetTypeInvalid    = errors.New("only stocks and ETFs can have stock trade details")
	ErrStockTradeExchangeInvalid     = errors.New("exchange must be NSE or BSE")
	ErrStockTradeOrderIDRequired     = errors.New("exchange order id is required")
	ErrStockTradeOrderIDTooLong      = errors.New("exchange order id must be at most 32 characters")
	ErrStockTradeOrderIDInvalid      = errors.New("exchange order id may contain only letters and digits")

	ErrDuplicateStockTradeDetails = errors.New("duplicate stock trade details")

	ErrStockTradeTxnInvalid = errors.New("invalid stock trade transaction")
)

// StockTradeDetails is the 1:1 exchange-trade extension of a Transaction.
// (Exchange, TradeDate, ExchangeOrderID) identifies the order: exchanges
// restart order numbering every trading day.
type StockTradeDetails struct {
	TransactionID   ID
	UserID          ID
	TradeDate       time.Time
	Exchange        Exchange
	ExchangeOrderID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type StockTradeDetailsParams struct {
	Transaction     *Transaction
	Instrument      *Instrument // the transaction's instrument
	AssetType       AssetType   // the instrument's asset type, from the lookup registry
	Exchange        Exchange
	ExchangeOrderID string
}

var exchangeOrderIDPattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// NewStockTradeDetails normalizes and validates input.
// On failure it returns apperr.ValidationError listing every invalid field.
func NewStockTradeDetails(p *StockTradeDetailsParams) (*StockTradeDetails, error) {
	if p.Transaction == nil {
		var errs apperr.ValidationError
		errs.Add("transaction", ErrStockTradeTransactionRequired)
		return nil, errs.Err()
	}

	d := &StockTradeDetails{
		TransactionID:   p.Transaction.ID,
		UserID:          p.Transaction.UserID,
		TradeDate:       p.Transaction.TradeDate,
		Exchange:        Exchange(strings.ToUpper(strings.TrimSpace(string(p.Exchange)))),
		ExchangeOrderID: strings.TrimSpace(p.ExchangeOrderID),
	}
	if err := d.Validate(p.Transaction, p.Instrument, p.AssetType); err != nil {
		return nil, err
	}

	return d, nil
}

// Validate mirrors the table's CHECK constraints. The table doesn't store the
// asset type, so the stock/ETF-only rule is enforced here against the instrument.
func (d *StockTradeDetails) Validate(txn *Transaction, inst *Instrument, at AssetType) error {
	var errs apperr.ValidationError

	if txn == nil || d.TransactionID.IsZero() || txn.ID != d.TransactionID || d.UserID.IsZero() || txn.UserID != d.UserID || !txn.TradeDate.Equal(d.TradeDate) {
		errs.Add("transaction", ErrStockTradeTransactionRequired)
	}

	if txn == nil || inst == nil || inst.ID != txn.InstrumentID || at.ID != inst.AssetTypeID ||
		(at.Code != AssetStock && at.Code != AssetETF) {
		errs.Add("assetType", ErrStockTradeAssetTypeInvalid)
	}

	if !d.Exchange.IsValid() {
		errs.Add("exchange", ErrStockTradeExchangeInvalid)
	}

	if err := validateExchangeOrderID(d.ExchangeOrderID); err != nil {
		errs.Add("exchangeOrderId", err)
	}

	return errs.Err()
}

func validateExchangeOrderID(exchangeOrderID string) error {
	switch {
	case exchangeOrderID == "":
		return ErrStockTradeOrderIDRequired
	case len(exchangeOrderID) > exchangeOrderIDMaxLen:
		return ErrStockTradeOrderIDTooLong
	case !exchangeOrderIDPattern.MatchString(exchangeOrderID):
		return ErrStockTradeOrderIDInvalid
	}
	return nil
}

type StockTradesOrderFilter struct {
	UserID           ID
	Exchanges        []Exchange
	TradeDates       []time.Time
	ExchangeOrderIDs []string
}

type StockTradeTxn struct {
	TransactionType TransactionType
	AssetType       AssetType
	Instrument      *Instrument
	*Transaction
	StockTrade *StockTradeDetails
}

func (s *StockTradeTxn) Validate() error {
	if err := s.Transaction.Validate(s.TransactionType); err != nil {
		return err
	}

	if err := s.StockTrade.Validate(s.Transaction, s.Instrument, s.AssetType); err != nil {
		return err
	}

	return nil
}

type StockTxn struct {
	UserID          ID
	DataSourceID    DataSourceID
	ImportID        ID
	AssetType       AssetType
	Line            uint32
	StockName       string
	Symbol          string
	ISIN            string
	Type            TransactionType
	Qty             decimal.Decimal
	Amount          decimal.Decimal
	Currency        Currency
	Exchange        Exchange
	ExchangeOrderID string
	ExecutedAt      time.Time
}

func (t *StockTxn) Validate() error {
	var errs apperr.ValidationError

	if t.UserID.IsZero() {
		errs.Add("userID", ErrUserIDRequired)
	}

	if t.DataSourceID.IsZero() {
		errs.Add("dataSourceID", ErrDataSourceIDRequired)
	}

	if err := t.AssetType.Validate(); err != nil {
		fields, err := utils.UnwrapValidationError(err)
		errs.Add(fmt.Sprintf("asset type %s", fields), err)
	}
	if t.AssetType.Code != AssetStock && t.AssetType.Code != AssetETF {
		errs.Add("asset type", ErrListingAssetTypeInvalid)
	}

	if err := validateInstrumentName(t.StockName); err != nil {
		errs.Add("stock name", err)
	}

	if err := validateSymbol(t.Symbol); err != nil {
		errs.Add("symbol", err)
	}

	if err := validateISIN(t.ISIN, t.AssetType.Code); err != nil {
		errs.Add("isin", err)
	}

	if err := t.Type.Validate(); err != nil {
		fields, err := utils.UnwrapValidationError(err)
		errs.Add(fmt.Sprintf("transaction type %s", fields), err)
	}

	if err := validateTxnQty(t.Qty); err != nil {
		errs.Add("quantity", err)
	}

	if err := validateTxnAmount(t.Amount); err != nil {
		errs.Add("amount", err)
	}

	if !t.Currency.IsValid() {
		errs.Add("currency", ErrCurrencyInvalid)
	}

	if !t.Exchange.IsValid() {
		errs.Add("exchange", ErrListingExchangeInvalid)
	}

	if err := validateExchangeOrderID(t.ExchangeOrderID); err != nil {
		errs.Add("exchange order id", err)
	}

	if t.ExecutedAt.IsZero() {
		errs.Add("executed at", ErrExecutedAtRequired)
	}

	return errs.Err()
}

func (t *StockTxn) ToStockTradeTxn(inst *Instrument) (*StockTradeTxn, error) {
	txn, err := NewTransaction(&TransactionParams{
		UserID:          t.UserID,
		DataSourceID:    t.DataSourceID,
		Instrument:      inst,
		TransactionType: t.Type,
		ImportID:        t.ImportID,
		TradeDate:       TradeDateOf(t.ExecutedAt),
		ExecutedAt:      t.ExecutedAt,
		Quantity:        t.Qty,
		Amount:          t.Amount,
		Currency:        t.Currency,
	})
	if err != nil {
		return nil, err
	}

	tradeDetails, err := NewStockTradeDetails(&StockTradeDetailsParams{
		Transaction:     txn,
		Instrument:      inst,
		AssetType:       t.AssetType,
		Exchange:        t.Exchange,
		ExchangeOrderID: t.ExchangeOrderID,
	})
	if err != nil {
		return nil, err
	}

	return &StockTradeTxn{
		TransactionType: t.Type,
		AssetType:       t.AssetType,
		Instrument:      inst,
		Transaction:     txn,
		StockTrade:      tradeDetails,
	}, nil
}
