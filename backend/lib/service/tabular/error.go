package tabular

import "errors"

var (
	ErrContentTypeNotSupported = errors.New("content type not supported")

	ErrNoSheet = errors.New("no sheet found")
)
