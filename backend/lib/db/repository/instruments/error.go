package instrumentsrepo

import "errors"

var (
	ErrInvalidStockType = errors.New("instrument is not a stock")
)
