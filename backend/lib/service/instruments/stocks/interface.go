package stocks

import (
	"coderchirag/folio-tracker/lib/domain"
	"context"
)

type Provider interface {
	DataSource() domain.DataSourceCode
	ParseTxns(ctx context.Context, imp *domain.ImportWithFile) ([]*domain.StockTxn, []*domain.ImportRowError, error)
}

type InstrumentRepo interface {
	GetManyWithListings(ctx context.Context, f *domain.ListingInstrumentFilter) ([]*domain.ListingInstrument, error)
	// Handles duplicates automatically, and returns the inserted / existing values
	// Should be called inside txn.
	InsertManyStocks(ctx context.Context, insts []*domain.Instrument, assetTypeMap map[domain.AssetTypeID]domain.AssetType) ([]*domain.Instrument, error)
	// Should be called inside txn.
	InsertListing(ctx context.Context, listing *domain.InstrumentListing, inst *domain.Instrument, assetType domain.AssetType) (*domain.InstrumentListing, error)
	// Should be called inside txn.
	UpdateListingSymbol(ctx context.Context, listing *domain.InstrumentListing, inst *domain.Instrument, assetType domain.AssetType) (*domain.InstrumentListing, error)
}

type Transactor interface {
	// WithinTx runs fn in one transaction: it commits if fn returns nil and rolls back otherwise.
	// fn may run more than once (retried on deadlock), so it must contain only database work.
	WithinTx(ctx context.Context, fn func(ctx context.Context, r *TxRepos) error, txName string) error
}
