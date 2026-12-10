package domain

import (
	"coderchirag/folio-tracker/lib/apperr"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"time"
)

// Limits mirror the instrument_listings table columns.
const listingSymbolMaxLen = 32 // VARCHAR(32) ascii

type Exchange string

func (e Exchange) Value() (driver.Value, error) {
	return string(e), nil
}

func (e Exchange) String() string {
	return string(e)
}

const (
	ExchangeNSE Exchange = "NSE"
	ExchangeBSE Exchange = "BSE"
)

func (e Exchange) IsValid() bool {
	switch e {
	case ExchangeBSE, ExchangeNSE:
		return true
	}
	return false
}

var (
	ErrListingInstrumentRequired = errors.New("instrument is required")
	ErrListingAssetTypeInvalid   = errors.New("only stocks and ETFs can have exchange listings")
	ErrListingExchangeInvalid    = errors.New("exchange must be NSE or BSE")
	ErrListingSymbolRequired     = errors.New("symbol is required")
	ErrListingSymbolTooLong      = errors.New("symbol must be at most 32 characters")
	ErrListingSymbolInvalid      = errors.New("symbol may contain only A-Z, 0-9, '-', '&' and '_'")
	ErrSymbolRecencyRequired     = errors.New("symbol recency date is required")

	ErrDuplicateExchangeSymbol       = errors.New("duplicate combination of exchange and symbol")
	ErrDuplicateInstrumentIDExchange = errors.New("duplicate combination of instrument_id and exchange")
)

// InstrumentListing is one exchange listing of an exchange-traded instrument.
// BSE listings carry the numeric scrip code as the symbol.
type InstrumentListing struct {
	ID            ID
	InstrumentID  ID
	Exchange      Exchange
	Symbol        string
	SymbolRecency time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type InstrumentListingParams struct {
	Instrument    *Instrument
	AssetType     AssetType // the instrument's asset type, from the lookup registry
	Exchange      Exchange
	Symbol        string
	SymbolRecency time.Time
}

var symbolPattern = regexp.MustCompile(`^[A-Z0-9&_-]+$`)

// NewInstrumentListing normalizes and validates input and assigns a fresh ID.
// On failure it returns apperr.ValidationError listing every invalid field.
func NewInstrumentListing(p *InstrumentListingParams) (*InstrumentListing, error) {
	if p.Instrument == nil {
		var errs apperr.ValidationError
		errs.Add("instrument", ErrListingInstrumentRequired)
		return nil, errs.Err()
	}

	l := &InstrumentListing{
		ID:            NewID(),
		InstrumentID:  p.Instrument.ID,
		Exchange:      Exchange(strings.ToUpper(strings.TrimSpace(string(p.Exchange)))),
		Symbol:        strings.ToUpper(strings.TrimSpace(p.Symbol)),
		SymbolRecency: p.SymbolRecency,
	}
	if err := l.Validate(p.Instrument, p.AssetType); err != nil {
		return nil, err
	}

	return l, nil
}

// Validate mirrors the table's CHECK constraints. The table doesn't store the
// asset type, so the stock/ETF-only rule is enforced here against the instrument.
func (l *InstrumentListing) Validate(inst *Instrument, at AssetType) error {
	var errs apperr.ValidationError

	if l.InstrumentID.IsZero() {
		errs.Add("instrument", ErrListingInstrumentRequired)
	}

	if inst == nil || inst.ID != l.InstrumentID || at.ID != inst.AssetTypeID ||
		(at.Code != AssetStock && at.Code != AssetETF) {
		errs.Add("assetType", ErrListingAssetTypeInvalid)
	}

	if !l.Exchange.IsValid() {
		errs.Add("exchange", ErrListingExchangeInvalid)
	}

	if err := validateSymbol(l.Symbol); err != nil {
		errs.Add("symbol", err)
	}

	if l.SymbolRecency.IsZero() {
		errs.Add("symbolRecency", ErrSymbolRecencyRequired)
	}

	return errs.Err()
}

func validateSymbol(symbol string) error {
	switch {
	case symbol == "":
		return ErrListingSymbolRequired
	case len(symbol) > listingSymbolMaxLen:
		return ErrListingSymbolTooLong
	case !symbolPattern.MatchString(symbol):
		return ErrListingSymbolInvalid
	}
	return nil
}

type ListingInstrument struct {
	*Instrument
	Listings []*InstrumentListing
}

type ListingInstrumentFilter struct {
	ISINs      []string
	AssetTypes []AssetTypeID
}
