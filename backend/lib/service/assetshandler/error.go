package assetshandler

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"errors"
	"fmt"
)

var (
	ErrNoValidInstrument = errors.New("no valid instrument to process the request")

	ErrJobTypeNotSupported    = errors.New("job type not supported")
	ErrImportTypeNotSupported = errors.New("import type not supported")
	ErrInstrumentNotSupported = errors.New("instrument not supported")
	ErrParseJobPayload        = errors.New("payload parse failed")

	ErrImportNotFound     = errors.New("import not found")
	ErrImportFileNotFound = errors.New("import file not found")

	ErrInternal = errors.New("internal server error")
)

const (
	ERR_INTERNAL = "ERR_INTERNAL"
)

func getHandlerError(err error, prefix string) error {
	if errors.Is(err, context.DeadlineExceeded) {
		// The cause is kept as text only: its chain may carry ErrPermanent (e.g. a provider wrapping ctx.Err()),
		// which would stop the scheduler from retrying an expired lease.
		return fmt.Errorf("%s.%s: %w: %v", logPrefix, prefix, domain.ErrLeaseExpired, err)
	} else if errors.Is(err, domain.ErrLeaseLost) {
		return fmt.Errorf("%s.%s: %w: %w", logPrefix, prefix, apperr.ErrPermanent, err)
	} else if apperr.IsValidation(err) && !errors.Is(err, apperr.ErrPermanent) {
		// Validations errors which are not already permanent errors
		return fmt.Errorf("%s.%s: %w: %w", logPrefix, prefix, apperr.ErrPermanent, err)
	} else {
		return fmt.Errorf("%s: %s: %w", logPrefix, prefix, err)
	}
}
