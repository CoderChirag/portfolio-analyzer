package stocks

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"errors"
	"fmt"
	"log/slog"
)

var (
	ErrProviderNotSupported = errors.New("provider not supported")

	ErrAssetTypeCodeNotFound = errors.New("asset type code not found in registry")
	ErrInstrumentNotFound    = errors.New("instrument not found for transaction")

	ErrNoStockTradesWriter = errors.New("stock trades writer is nil")

	ErrInvalidStock   = errors.New("invalid stock/etf details")
	ErrInvalidListing = errors.New("invalid combination of stock/etf exchange and symbol")
	ErrInvalidTxn     = errors.New("invalid stock transaction")

	ErrRowsFailed = errors.New("one or more rows failed")
)

const (
	INVALID_STOCK         = "INVALID_STOCK"
	INVALID_STOCK_LISTING = "INVALID_STOCK_LISTING"
	INVALID_TXN           = "INVALID_TXN"

	ROW_ERR = "ROW_ERR"
)

func handleDuplicateError(imp *domain.Import, prefix string, action string, err error) error {
	var dup *apperr.DuplicateError
	if errors.As(err, &dup) {
		slog.Warn(
			"ingoring duplicate error",
			"type",
			"DuplicateError",
			"importId",
			imp.ID.String(),
			"path",
			fmt.Sprintf("%s.%s", logPrefix, prefix),
			"action",
			action,
			"err",
			err.Error(),
		)
		return nil
	}
	return fmt.Errorf("%s.%s: %s: %w", logPrefix, prefix, action, err)
}

func handleUpdateListingError(imp *domain.Import, prefix string, action string, err error) error {
	if errors.Is(err, apperr.ErrConflict) {
		slog.Warn(
			"symbol recency moved",
			"type",
			"Conflict",
			"importId",
			imp.ID.String(),
			"path",
			fmt.Sprintf("%s.%s", logPrefix, prefix),
			"action",
			action,
			"err",
			err.Error(),
		)
		return nil
	} else if errors.Is(err, apperr.ErrNotFound) {
		slog.Warn(
			"listing was deleted",
			"type",
			"Conflict",
			"importId",
			imp.ID.String(),
			"path",
			fmt.Sprintf("%s.%s", logPrefix, prefix),
			"action",
			action,
			"err",
			err.Error(),
		)
		return nil
	}
	return fmt.Errorf("%s.%s: %s: %w", logPrefix, prefix, action, err)
}

func getInvalidStockMsg(err error) string {
	if apperr.IsValidation(err) {
		return err.Error()
	}
	return ErrInvalidStock.Error()
}

func getInvalidListingMsg(err error) string {
	if apperr.IsValidation(err) {
		return err.Error()
	}
	return ErrInvalidListing.Error()
}

func getInvalidTxnMsg(err error) string {
	if apperr.IsValidation(err) {
		return err.Error()
	}
	return ErrInvalidTxn.Error()
}
