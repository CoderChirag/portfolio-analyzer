package stocksgroww

import (
	"coderchirag/folio-tracker/lib/domain"
	"coderchirag/folio-tracker/lib/lookup"
	"context"
)

type Parser interface {
	Parse(ctx context.Context, content []byte, contentType domain.ContentType) (*domain.TableData, error)
}

type Registry struct {
	AssetType       *lookup.Registry[domain.AssetTypeID, domain.AssetTypeCode, domain.AssetType]
	TransactionType *lookup.Registry[domain.TransactionTypeID, domain.TransactionTypeCode, domain.TransactionType]
	DataSource      *lookup.Registry[domain.DataSourceID, domain.DataSourceCode, domain.DataSource]
}
