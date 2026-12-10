package stocksgroww

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"coderchirag/folio-tracker/lib/utils"
	"errors"
	"fmt"
)

var (
	ErrParserNotFound       = errors.New("parser is nil")
	ErrDataSourceIDNotFound = errors.New("data source id not found in registry")

	ErrInvalidRow         = errors.New("invalid row")
	ErrMissingHeaders     = errors.New("missing headers row")
	ErrHeadersNotFound    = errors.New("required headers not found in the sheet")
	ErrMissingColumns     = errors.New("missing columns")
	ErrInvalidValue       = errors.New("invalid value")
	ErrInvalidTxnType     = errors.New("invalid transaction type")
	ErrDecimalParse       = errors.New("invalid number")
	ErrInvalidExchange    = errors.New("invalid exchange")
	ErrTimeParse          = errors.New("time parse error")
	ErrInvalidOrderStatus = errors.New("invalid order status")

	ErrAssetTypeNotFound = errors.New("asset type not found in the registry")
	ErrTxnTypeNotFound   = errors.New("transaction type not found in the registry")

	ErrInternal   = errors.New("internal error")
	ErrRowsFailed = errors.New("one or more rows failed")
)

const (
	FILE_ERR        = "FILE_ERR"
	ROW_INVALID     = "ROW_INVALID"
	COLUMNS_MISSING = "COLUMNS_MISSING"
	FIELD_INVALID   = "FIELD_INVALID"
	INTERNAL_ERR    = "INTERNAL_ERR"

	ROW_ERR = "ROW_ERR"
)

// Unwraps validation errors
func buildRowError(p *domain.ImportRowErrorParams) (*domain.ImportRowError, error) {
	rowErr, err := domain.NewImportRowError(p)
	if err != nil {
		if apperr.IsValidation(err) {
			// unwrapping validation err as this is a 500, not a 422
			_, e := utils.UnwrapValidationError(err)
			return nil, fmt.Errorf("import_row_err: %w", e)
		}
		return nil, err
	}
	return rowErr, nil
}

func populateVEToImp(err error, imp *domain.Import) error {
	if apperr.IsValidation(err) {
		imp.ErrorCode = FILE_ERR
		_, e := utils.UnwrapValidationError(err)
		imp.ErrorMsg = e.Error()
		return nil
	}
	return err
}

func populateErrDetToImp(imp *domain.Import, permanent bool, prefix string, err error) error {
	if imp.ErrorCode == "" {
		imp.ErrorCode = INTERNAL_ERR
		imp.ErrorMsg = ErrInternal.Error()
	}
	if permanent {
		return fmt.Errorf("%s.%s: %w: %w", logPrefix, prefix, apperr.ErrPermanent, err)
	}
	return fmt.Errorf("%s.%s: %w", logPrefix, prefix, err)
}
