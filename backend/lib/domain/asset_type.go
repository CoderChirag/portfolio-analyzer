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

const assetTypeNameMaxLen = 64

var (
	ErrAssetTypeIDRequired   = errors.New("asset type id is required")
	ErrAssetTypeCodeInvalid  = errors.New("asset type code invalid")
	ErrAssetTypeNameRequired = errors.New("asset type name is required")
	ErrAssetTypeNameTooLong  = errors.New("asset type name too long")
	ErrAssetTypeNameInvalid  = errors.New("asset type name invalid")
)

type AssetTypeID uint16

// IsZero reports whether id is the zero value (never assigned).
func (d AssetTypeID) IsZero() bool {
	return d == 0
}

func (d AssetTypeID) Value() (driver.Value, error) {
	return int64(d), nil
}

type AssetTypeCode string

func (d AssetTypeCode) IsEmpty() bool {
	return d == ""
}

const (
	AssetStock AssetTypeCode = "STOCK"
	AssetETF   AssetTypeCode = "ETF"
	AssetMF    AssetTypeCode = "MF"
)

func (d AssetTypeCode) IsValid() bool {
	switch d {
	case AssetStock, AssetETF, AssetMF:
		return true
	}
	return false
}

func (d AssetTypeCode) Value() (driver.Value, error) {
	return string(d), nil
}

func (d AssetTypeCode) String() string {
	return string(d)
}

var _ lookup.Entry[AssetTypeID, AssetTypeCode] = AssetType{}

type AssetType struct {
	ID        AssetTypeID
	Code      AssetTypeCode
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (a AssetType) Validate() error {
	var errs apperr.ValidationError
	if a.ID.IsZero() {
		errs.Add("id", ErrAssetTypeIDRequired)
	}

	if !a.Code.IsValid() {
		errs.Add("code", ErrAssetTypeCodeInvalid)
	}

	if a.Name == "" {
		errs.Add("name", ErrAssetTypeNameRequired)
	} else if utf8.RuneCountInString(a.Name) > assetTypeNameMaxLen {
		errs.Add("name", ErrAssetTypeNameTooLong)
	} else if strings.IndexFunc(a.Name, unicode.IsControl) >= 0 {
		errs.Add("name", ErrAssetTypeNameInvalid)
	}

	return errs.Err()
}

func (a AssetType) LookupID() AssetTypeID {
	return a.ID
}

func (a AssetType) LookupCode() AssetTypeCode {
	return a.Code
}
