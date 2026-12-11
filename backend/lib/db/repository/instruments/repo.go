package instrumentsrepo

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/db"
	"coderchirag/folio-tracker/lib/db/repository"
	"coderchirag/folio-tracker/lib/db/repository/internal/dberr"
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/model"
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/table"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"fmt"

	mysqldialect "github.com/go-jet/jet/v2/mysql"
)

const (
	logPrefix                    = "repo:Instrument"
	getWithListingsLogPrefix     = "GetManyWithListings"
	insertManyStocksLogPrefix    = "InsertManyStocks"
	insertListingLogPrefix       = "InsertListing"
	updateListingSymbolLogPrefix = "UpdateListingSymbol"
)

var instrumentUniqueKeys = map[string]dberr.UniqueKeyField{
	"uq_instruments_isin": {Field: "isin", Reason: domain.ErrDuplicateISIN},
}

var instrumentListingUniqueKeys = map[string]dberr.UniqueKeyField{
	"uq_listings_exchange_symbol":     {Field: "exchange,symbol", Reason: domain.ErrDuplicateExchangeSymbol},
	"uq_listings_instrument_exchange": {Field: "instrument_id,exchange", Reason: domain.ErrDuplicateInstrumentIDExchange},
}

type Instrument struct {
	db db.DBTX
}

func New(db db.DBTX) *Instrument {
	return &Instrument{
		db: db,
	}
}

func (r *Instrument) WithTx(tx db.DBTX) *Instrument {
	return &Instrument{
		db: tx,
	}
}

func (r *Instrument) GetManyWithListings(ctx context.Context, filter *domain.ListingInstrumentFilter) ([]*domain.ListingInstrument, error) {
	var cond mysqldialect.BoolExpression
	q := mysqldialect.SELECT(
		table.Instruments.AllColumns,
		table.InstrumentListings.AllColumns,
	).FROM(
		table.Instruments.LEFT_JOIN(
			table.InstrumentListings,
			table.Instruments.ID.EQ(table.InstrumentListings.InstrumentID),
		),
	)

	if filter != nil {
		isinsFilter := make([]mysqldialect.Expression, len(filter.ISINs))
		assetTypesFilter := make([]mysqldialect.Expression, len(filter.AssetTypes))
		for i, isin := range filter.ISINs {
			isinsFilter[i] = mysqldialect.String(isin)
		}
		for i, at := range filter.AssetTypes {
			assetTypesFilter[i] = mysqldialect.Uint16(uint16(at))
		}

		if len(isinsFilter) > 0 {
			cond = table.Instruments.Isin.IN(isinsFilter...)
		}
		if len(assetTypesFilter) > 0 {
			if cond == nil {
				cond = table.Instruments.AssetTypeID.IN(assetTypesFilter...)
			} else {
				cond = cond.AND(table.Instruments.AssetTypeID.IN(assetTypesFilter...))
			}
		}
	}

	if cond != nil {
		q = q.WHERE(cond)
	}

	q = q.ORDER_BY(
		table.Instruments.ID,
		table.InstrumentListings.ID,
	)

	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:query", logPrefix, getWithListingsLogPrefix), q)

	var rows []*struct {
		*model.Instruments
		Listings []*model.InstrumentListings
	}
	if err := q.QueryContext(ctx, r.db, &rows); err != nil {
		return nil, fmt.Errorf("%s.%s: query instrument and instrument_listings: %w", logPrefix, getWithListingsLogPrefix, dberr.MapError(err))
	}

	out := make([]*domain.ListingInstrument, len(rows))
	for i, inst := range rows {
		out[i] = &domain.ListingInstrument{
			Instrument: toInstrumentDomain(inst.Instruments),
			Listings:   make([]*domain.InstrumentListing, len(inst.Listings)),
		}
		for j, l := range inst.Listings {
			out[i].Listings[j] = toInstrumentListingDomain(l)
		}
	}
	return out, nil
}

// Handles duplicates automatically, and returns the inserted / exisiting values
// Should be called inside txn.
func (r *Instrument) InsertManyStocks(ctx context.Context, insts []*domain.Instrument, assetTypesMap map[domain.AssetTypeID]domain.AssetType) ([]*domain.Instrument, error) {
	if len(insts) == 0 {
		return []*domain.Instrument{}, nil
	}

	isins := []mysqldialect.Expression{}
	rows := make([]*model.Instruments, len(insts))
	for i, inst := range insts {
		at := assetTypesMap[inst.AssetTypeID]
		if !inst.IsStock(at) {
			var ve apperr.ValidationError
			ve.Add("asset_type", ErrInvalidStockType)
			return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, insertManyStocksLogPrefix, ve)
		}
		if err := inst.Validate(at); err != nil {
			return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, insertManyStocksLogPrefix, err)
		}
		rows[i] = toInstrumentModel(inst)
		isins = append(isins, mysqldialect.String(inst.ISIN))
	}

	q1 := table.Instruments.
		INSERT(table.Instruments.AllColumns.Except(
			table.Instruments.CreatedAt,
			table.Instruments.UpdatedAt,
		)).MODELS(rows).
		ON_DUPLICATE_KEY_UPDATE(table.Instruments.ID.SET(table.Instruments.ID))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert", logPrefix, insertManyStocksLogPrefix), q1)

	if _, err := q1.ExecContext(ctx, r.db); err != nil {
		return nil, fmt.Errorf("%s.%s: insert: %w", logPrefix, insertManyStocksLogPrefix, dberr.MapWriteError(err, instrumentUniqueKeys))
	}

	q2 := table.Instruments.
		SELECT(table.Instruments.AllColumns).
		FROM(table.Instruments).
		WHERE(table.Instruments.Isin.IN(isins...)).
		ORDER_BY(table.Instruments.ID)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, insertManyStocksLogPrefix), q2)

	var reloaded []*model.Instruments
	if err := q2.QueryContext(ctx, r.db, &reloaded); err != nil {
		return nil, fmt.Errorf("%s.%s: reload instruments: %w", logPrefix, insertManyStocksLogPrefix, dberr.MapError(err))
	}

	out := make([]*domain.Instrument, len(reloaded))
	for i, inst := range reloaded {
		out[i] = toInstrumentDomain(inst)
	}
	return out, nil
}

// Should be called inside txn.
func (r *Instrument) InsertListing(ctx context.Context, listing *domain.InstrumentListing, inst *domain.Instrument, at domain.AssetType) (*domain.InstrumentListing, error) {
	if err := listing.Validate(inst, at); err != nil {
		return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, insertListingLogPrefix, err)
	}

	row := toInstrumentListingModel(listing)
	q := table.InstrumentListings.
		INSERT(table.InstrumentListings.AllColumns.Except(
			table.InstrumentListings.CreatedAt,
			table.InstrumentListings.UpdatedAt,
		)).MODEL(row)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert", logPrefix, insertListingLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return nil, fmt.Errorf("%s.%s: insert listing: %w", logPrefix, insertListingLogPrefix, dberr.MapWriteError(err, instrumentListingUniqueKeys))
	}

	q2 := table.InstrumentListings.SELECT(
		table.InstrumentListings.AllColumns,
	).FROM(table.InstrumentListings).WHERE(
		table.InstrumentListings.ID.EQ(mysqldialect.Blob(listing.ID.Binary())),
	)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, insertListingLogPrefix), q2)

	var reloaded model.InstrumentListings
	if err := q2.QueryContext(ctx, r.db, &reloaded); err != nil {
		return nil, fmt.Errorf("%s.%s: reload: %w", logPrefix, insertListingLogPrefix, dberr.MapError(err))
	}

	return toInstrumentListingDomain(&reloaded), nil
}

// Should be called inside txn.
func (r *Instrument) UpdateListingSymbol(ctx context.Context, listing *domain.InstrumentListing, inst *domain.Instrument, at domain.AssetType) (*domain.InstrumentListing, error) {
	if err := listing.Validate(inst, at); err != nil {
		return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, updateListingSymbolLogPrefix, err)
	}

	row := toInstrumentListingModel(listing)
	q := table.InstrumentListings.
		UPDATE().
		SET(
			table.InstrumentListings.Symbol.SET(mysqldialect.String(row.Symbol)),
			table.InstrumentListings.SymbolRecency.SET(mysqldialect.TimestampT(row.SymbolRecency)),
		).
		WHERE(mysqldialect.AND(
			table.InstrumentListings.ID.EQ(mysqldialect.Blob(row.ID.Binary())),
			table.InstrumentListings.InstrumentID.EQ(mysqldialect.Blob(inst.ID.Binary())),
			// this check ensures that symbol_recency can never go backwards
			table.InstrumentListings.SymbolRecency.LT_EQ(mysqldialect.TimestampT(row.SymbolRecency)),
		))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:update", logPrefix, updateListingSymbolLogPrefix), q)

	res, err := q.ExecContext(ctx, r.db)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: update listing: %w", logPrefix, updateListingSymbolLogPrefix, dberr.MapWriteError(err, instrumentListingUniqueKeys))
	}

	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("%s.%s: rows_affected: %w", logPrefix, updateListingSymbolLogPrefix, dberr.MapError(err))
	}

	var cur model.InstrumentListings
	q2 := table.InstrumentListings.
		SELECT(table.InstrumentListings.AllColumns).
		FROM(table.InstrumentListings).
		WHERE(mysqldialect.AND(
			table.InstrumentListings.ID.EQ(mysqldialect.Blob(listing.ID.Binary())),
			table.InstrumentListings.InstrumentID.EQ(mysqldialect.Blob(inst.ID.Binary())),
		))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, updateListingSymbolLogPrefix), q2)

	if err := q2.QueryContext(ctx, r.db, &cur); err != nil {
		return nil, fmt.Errorf("%s.%s: reload: %w", logPrefix, updateListingSymbolLogPrefix, dberr.MapError(err)) // ErrNotFound if row gone
	}

	if n == 0 {
		// symbol recency moved on
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, updateListingSymbolLogPrefix, apperr.ErrConflict)
	}

	return toInstrumentListingDomain(&cur), nil
}
