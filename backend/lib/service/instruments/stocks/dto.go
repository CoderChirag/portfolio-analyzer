package stocks

import (
	"coderchirag/folio-tracker/lib/domain"
	"coderchirag/folio-tracker/lib/lookup"
	"time"
)

type TxRepos struct {
	Instruments InstrumentRepo
}

type Registry struct {
	AssetType *lookup.Registry[domain.AssetTypeID, domain.AssetTypeCode, domain.AssetType]
}

type tradeKey struct {
	date     string // "2006-01-02"
	exchange domain.Exchange
	orderID  string
}

func keyOf(d time.Time, ex domain.Exchange, id string) tradeKey {
	return tradeKey{
		date:     d.Format(time.DateOnly),
		exchange: ex,
		orderID:  id,
	}
}
