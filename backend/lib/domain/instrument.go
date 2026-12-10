package domain

import (
	"coderchirag/folio-tracker/lib/apperr"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits mirror the instruments table columns.
const instrumentNameMaxLen = 255 // VARCHAR(255), counted in characters

var (
	ErrInstrumentAssetTypeRequired = errors.New("asset type is required")
	ErrInstrumentNameRequired      = errors.New("name is required")
	ErrInstrumentNameTooLong       = errors.New(fmt.Sprintf("name must be at most %d characters", instrumentNameMaxLen))
	ErrInstrumentNameInvalid       = errors.New("name contains invalid characters")
	ErrInstrumentISINRequired      = errors.New("ISIN is required for stocks and ETFs")
	ErrInstrumentISINInvalid       = errors.New("ISIN must be 2 letters, 9 letters/digits and a check digit")
	ErrDuplicateISIN               = errors.New("duplicate isin")
)

type Instrument struct {
	ID          ID
	AssetTypeID AssetTypeID
	Name        string
	ISIN        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// InstrumentParams uses named fields so string arguments can't be swapped by position.
type InstrumentParams struct {
	AssetType AssetType // from the lookup registry; carries both ID and Code
	Name      string
	ISIN      string
}

var isinPattern = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{9}[0-9]$`)

// NewInstrument normalizes and validates input and assigns a fresh ID.
// On failure it returns apperr.ValidationError listing every invalid field.
func NewInstrument(p *InstrumentParams) (*Instrument, error) {
	i := &Instrument{
		ID:          NewID(),
		AssetTypeID: p.AssetType.ID,
		Name:        strings.TrimSpace(p.Name),
		ISIN:        strings.ToUpper(strings.TrimSpace(p.ISIN)),
	}
	if err := i.Validate(p.AssetType); err != nil {
		return nil, err
	}

	return i, nil
}

// Validate checks every field and reports all problems, not just the first.
// It mirrors the table's CHECK constraints so bad data fails here, not at INSERT.
func (i *Instrument) Validate(at AssetType) error {
	var errs apperr.ValidationError

	if i.AssetTypeID.IsZero() || at.Code.IsEmpty() || at.ID != i.AssetTypeID {
		errs.Add("assetType", ErrInstrumentAssetTypeRequired)
	}

	if err := validateInstrumentName(i.Name); err != nil {
		errs.Add("name", err)
	}

	if err := validateISIN(i.ISIN, at.Code); err != nil {
		errs.Add("isin", err)
	}

	return errs.Err()
}

func (i *Instrument) IsStock(at AssetType) bool {
	return i.AssetTypeID == at.ID && (at.Code == AssetStock || at.Code == AssetETF)
}

func validateInstrumentName(name string) error {
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return ErrInstrumentNameRequired
	case n > instrumentNameMaxLen:
		return ErrInstrumentNameTooLong
	case strings.IndexFunc(name, unicode.IsControl) >= 0:
		return ErrInstrumentNameInvalid
	}
	return nil
}

func validateISIN(isin string, assetType AssetTypeCode) error {
	switch {
	case isin != "" && !isinPattern.MatchString(isin):
		return ErrInstrumentISINInvalid
	case isin == "" && assetType != "" && assetType != AssetMF:
		return ErrInstrumentISINRequired
	}
	return nil
}
