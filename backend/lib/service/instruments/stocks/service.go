package stocks

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"coderchirag/folio-tracker/lib/utils"
	"context"
	"fmt"
	"slices"
)

const (
	logPrefix                                                     = "instrument:stocks"
	importTxnsLogPrefix                                           = "ImportTxns"
	resolveStocksLogPrefix                                        = "resolveStocks"
	insertInstrumentsAndListingsLogPrefix                         = "insertInstrumentsAndListings"
	insertInstrumentsAndListingsWithinTxLogPrefix                 = "insertInstrumentsAndListings:WithinTx"
	insertOrUpdateListingsForExistingInstrumentsLogPrefix         = "insertOrUpdateListingsForExistingInstruments"
	insertOrUpdateListingsForExistingInstrumentsWithinTxLogPrefix = "insertOrUpdateListingsForExistingInstrumentsLogPrefix:WithinTx"
	latestListingsLogPrefix                                       = "latestListings"
	getTxnsLogPrefix                                              = "getTxns"
)

type BatchSize struct {
	MaxImportTxnBatchSize int
}

type Stocks struct {
	providers []Provider
	repos     *TxRepos
	reg       *Registry
	tx        Transactor
	batchSize *BatchSize
}

type StocksParams struct {
	Providers []Provider
	Repos     *TxRepos
	Reg       *Registry
	Tx        Transactor
	BatchSize *BatchSize
}

func New(p *StocksParams) *Stocks {
	return &Stocks{
		providers: p.Providers,
		repos:     p.Repos,
		reg:       p.Reg,
		tx:        p.Tx,
		batchSize: p.BatchSize,
	}
}

func (s *Stocks) AssetType() []domain.AssetTypeCode {
	return []domain.AssetTypeCode{
		domain.AssetStock,
		domain.AssetETF,
	}
}

func (s *Stocks) getProvider(ds domain.DataSourceCode) Provider {
	for _, pr := range s.providers {
		if pr.DataSource() == ds {
			return pr
		}
	}
	return nil
}

func (s *Stocks) ImportTxns(ctx context.Context, imp *domain.ImportWithFile) (domain.Planner, []*domain.ImportRowError, error) {
	var ve apperr.ValidationError
	provider := s.getProvider(imp.Kind.DataSource())
	if provider == nil {
		ve.Add("import txns datasource", fmt.Errorf("%s.%s: %w: %s", logPrefix, importTxnsLogPrefix, ErrProviderNotSupported, string(imp.Kind.DataSource())))
		return nil, nil, ve
	}

	stockTxns, rowErrs, err := provider.ParseTxns(ctx, imp)
	if err != nil {
		// parsing failure itself
		return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, importTxnsLogPrefix, err)
	} else if len(rowErrs) == 0 && imp.ErrorCode != "" {
		// import failed here, but a file-level failure, not parsing error itself.
		s.updateImportStatus(imp.Import, rowErrs)
		return nil, nil, nil
	}

	// Rows whose listing is invalid become row errors in resolveStocks, and getTxns skips them.
	failed := map[*domain.StockTxn]bool{}
	insts, impRowErrs, err := s.resolveStocks(ctx, imp.Import, stockTxns, failed, s.batchSize.MaxImportTxnBatchSize)
	if err != nil {
		return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, importTxnsLogPrefix, err)
	}

	rowErrs = append(rowErrs, impRowErrs...)

	txns, impRowErrs, err := s.getTxns(imp.Import, insts, stockTxns, failed)
	if err != nil {
		return nil, rowErrs, fmt.Errorf("%s.%s: %w", logPrefix, importTxnsLogPrefix, err)
	}

	rowErrs = append(rowErrs, impRowErrs...)

	s.updateImportStatus(imp.Import, rowErrs)

	plan := newImportTxnsPlanner(&txnsPlannerParams{
		BatchSize: s.batchSize.MaxImportTxnBatchSize,
		Txns:      txns,
		Import:    imp.Import,
	})
	return plan, rowErrs, nil
}

func (s *Stocks) updateImportStatus(imp *domain.Import, rowErrs []*domain.ImportRowError) {
	if imp.ErrorCode == "" && len(rowErrs) == 0 {
		imp.Status = domain.ImportSucceeded
	} else if len(rowErrs) > 0 {
		imp.ErrorCode = ROW_ERR
		imp.ErrorMsg = ErrRowsFailed.Error()
		imp.Status = domain.ImportCompletedWithErrors
	} else {
		imp.Status = domain.ImportFailed
	}
}

func (s *Stocks) resolveStocks(ctx context.Context, imp *domain.Import, stockTxns []*domain.StockTxn, failed map[*domain.StockTxn]bool, batchSize int) (map[string]*domain.Instrument, []*domain.ImportRowError, error) {
	var ve apperr.ValidationError
	rowErrs := []*domain.ImportRowError{}
	instsMap := map[string]*domain.Instrument{}
	stockTxnsMap := map[string][]*domain.StockTxn{}
	isins := []string{}
	for _, t := range stockTxns {
		if _, exists := stockTxnsMap[t.ISIN]; !exists {
			isins = append(isins, t.ISIN)
		}
		stockTxnsMap[t.ISIN] = append(stockTxnsMap[t.ISIN], t)
	}
	if len(isins) == 0 {
		return instsMap, rowErrs, nil
	}

	assetTypes := make([]domain.AssetTypeID, 0)
	assetTypesMap := map[domain.AssetTypeID]domain.AssetType{}
	for _, code := range s.AssetType() {
		at, exists := s.reg.AssetType.ByCode(code)
		if !exists {
			ve.Add("asset type", fmt.Errorf("%s.%s: %w: %s", logPrefix, resolveStocksLogPrefix, ErrAssetTypeCodeNotFound, string(code)))
			return nil, nil, ve
		}
		assetTypes = append(assetTypes, at.ID)
		assetTypesMap[at.ID] = at
	}

	o := 0
	for chunk := range slices.Chunk(isins, batchSize) {
		// fetch exisiting instruments
		insts, err := s.repos.Instruments.GetManyWithListings(ctx,
			&domain.ListingInstrumentFilter{
				ISINs:      chunk,
				AssetTypes: assetTypes,
			},
		)
		if err != nil {
			return nil, nil, fmt.Errorf("%s.%s: get with listings, offset: %d: %w", logPrefix, resolveStocksLogPrefix, o, err)
		}

		impRowErrs, err := s.insertOrUpdateListingsForExistingInstruments(ctx, imp, o,
			insts, instsMap, stockTxnsMap, assetTypesMap, failed,
		)
		if err != nil {
			return nil, nil, err
		}

		rowErrs = append(rowErrs, impRowErrs...)

		o++
	}

	// insert missing instruments and listings
	missingISINs, missingStockTxnsMap := utils.NotIn(instsMap, stockTxnsMap)

	// Instrument inserts run outside any transaction,
	// so each multi-row INSERT … ON DUPLICATE KEY UPDATE is its own transaction.
	// It locks uq_instruments_isin entries in the order of the VALUES list.
	// Two workers inserting [A, B] and [B, A] at the same time each hold one lock and
	// wait for the other, which is a deadlock (1213).
	slices.Sort(missingISINs) // gives the same chunks in the same order on every worker
	if len(missingISINs) > 0 {
		impRowErrs, err := s.insertInstrumentsAndListings(ctx, imp, batchSize, instsMap, missingISINs, missingStockTxnsMap, stockTxnsMap, assetTypesMap, failed)
		if err != nil {
			return nil, nil, err
		}

		rowErrs = append(rowErrs, impRowErrs...)
	}

	return instsMap, rowErrs, nil
}

func (s *Stocks) insertOrUpdateListingsForExistingInstruments(
	ctx context.Context,
	imp *domain.Import,
	offset int,
	insts []*domain.ListingInstrument,
	instsMap map[string]*domain.Instrument,
	stockTxnsMap map[string][]*domain.StockTxn,
	assetTypesMap map[domain.AssetTypeID]domain.AssetType,
	failed map[*domain.StockTxn]bool,
) ([]*domain.ImportRowError, error) {
	rowErrs := []*domain.ImportRowError{}
	for _, inst := range insts {
		instsMap[inst.ISIN] = inst.Instrument
		at := assetTypesMap[inst.AssetTypeID]

		latest, impRowErrs, err := s.latestListings(imp, offset, inst.Instrument, at, stockTxnsMap[inst.ISIN], failed)
		if err != nil {
			return nil, err
		}
		rowErrs = append(rowErrs, impRowErrs...)

		existing := map[domain.Exchange]*domain.InstrumentListing{}
		for _, l := range inst.Listings {
			existing[l.Exchange] = l
		}

		// Per exchange: insert the listing if it's missing, else update the symbol
		// if the file's latest trade is newer than the listing and uses a different symbol.
		for exchange, l := range latest {
			cur, exists := existing[exchange]
			if !exists {
				var updatedListing *domain.InstrumentListing
				if err := s.tx.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
					updatedListing, err = r.Instruments.InsertListing(ctx, l, inst.Instrument, at)
					if err != nil {
						if e := handleDuplicateError(
							imp,
							insertOrUpdateListingsForExistingInstrumentsWithinTxLogPrefix,
							fmt.Sprintf("insert_listing:existing_instrument, offset: %d", offset),
							err,
						); e != nil {
							return e
						}
					}
					return nil
				}, fmt.Sprintf("insert_listing_%s", inst.ISIN)); err != nil {
					return nil, err
				}
				if updatedListing != nil && l != nil {
					*l = *updatedListing
				}
				continue
			}

			if cur.Symbol == l.Symbol || !l.SymbolRecency.After(cur.SymbolRecency) {
				continue
			}

			upd := *cur
			upd.Symbol, upd.SymbolRecency = l.Symbol, l.SymbolRecency
			var updatedListing *domain.InstrumentListing
			if err := s.tx.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
				updatedListing, err = r.Instruments.UpdateListingSymbol(ctx, &upd, inst.Instrument, at)
				if err != nil {
					if e := handleUpdateListingError(imp, insertOrUpdateListingsForExistingInstrumentsWithinTxLogPrefix, fmt.Sprintf("update_listing:exisiting_instrument, offset: %d", offset), err); e != nil {
						if ee := handleDuplicateError(
							imp,
							insertOrUpdateListingsForExistingInstrumentsWithinTxLogPrefix,
							fmt.Sprintf("update_listing:exisiting_instrument, offset: %d", offset),
							err,
						); ee != nil {
							return ee
						}
					}
				}
				return nil
			}, fmt.Sprintf("update_listing_symbol_%s", inst.ISIN)); err != nil {
				return nil, err
			}
			if updatedListing != nil && l != nil {
				*l = *updatedListing
			}
		}
	}
	return rowErrs, nil
}

func (s *Stocks) insertInstrumentsAndListings(
	ctx context.Context,
	imp *domain.Import,
	batchSize int,
	instsMap map[string]*domain.Instrument,
	missingISINs []string,
	missingStockTxnsMap map[string][]*domain.StockTxn,
	stockTxnsMap map[string][]*domain.StockTxn,
	assetTypesMap map[domain.AssetTypeID]domain.AssetType,
	failed map[*domain.StockTxn]bool,
) ([]*domain.ImportRowError, error) {
	rowErrs := []*domain.ImportRowError{}
	offset := 0
	for chunk := range slices.Chunk(missingISINs, batchSize) {
		missingInsts := []*domain.Instrument{}
		for _, isin := range chunk {
			txns := missingStockTxnsMap[isin]
			if len(txns) == 0 {
				continue
			}

			inst, err := domain.NewInstrument(&domain.InstrumentParams{
				AssetType: txns[0].AssetType,
				Name:      txns[len(txns)-1].StockName,
				ISIN:      txns[0].ISIN,
			})
			if err != nil {
				for _, t := range txns {
					rowErr, e := domain.NewImportRowError(&domain.ImportRowErrorParams{
						ImportID:   t.ImportID,
						LineNumber: t.Line,
						Field:      "",
						Code:       INVALID_STOCK,
						Message:    getInvalidStockMsg(err),
					})
					if e != nil {
						return nil, fmt.Errorf("%s.%s: new_instrument:new_import_row_error, offset: %d: %w: %w", logPrefix, insertInstrumentsAndListingsLogPrefix, offset, apperr.ErrPermanent, err)
					}
					imp.RowsFailed++
					rowErrs = append(rowErrs, rowErr)
				}
				continue
			}
			missingInsts = append(missingInsts, inst)
		}

		// insert instruments
		var insts []*domain.Instrument
		if err := s.tx.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
			var err error
			insts, err = r.Instruments.InsertManyStocks(ctx, missingInsts, assetTypesMap)
			if err != nil {
				// duplicate error handling not needed for insert many functions
				// as the function will use ON DUPLICATE KEY UPDATE.
				return fmt.Errorf("%s.%s: insert many instruments, offset: %d: %w", logPrefix, insertInstrumentsAndListingsWithinTxLogPrefix, offset, err)
			}
			return nil
		}, fmt.Sprintf("insert_many_stocks_%s", imp.ID.String())); err != nil {
			return nil, err
		}

		// collect instrument listings from stock txns, and then insert each
		for _, inst := range insts {
			instsMap[inst.ISIN] = inst
			at := assetTypesMap[inst.AssetTypeID]

			latest, impRowErrs, err := s.latestListings(imp, offset, inst, at, stockTxnsMap[inst.ISIN], failed)
			if err != nil {
				return nil, err
			}
			rowErrs = append(rowErrs, impRowErrs...)

			for _, listing := range latest {
				var updatedListing *domain.InstrumentListing
				if err := s.tx.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
					updatedListing, err = r.Instruments.InsertListing(ctx, listing, inst, at)
					if err != nil {
						if e := handleDuplicateError(
							imp,
							insertInstrumentsAndListingsWithinTxLogPrefix,
							fmt.Sprintf("insert_listing:new_instrument: %d", offset),
							err,
						); e != nil {
							return e
						}
					}
					return nil
				}, fmt.Sprintf("insert_listing_%s", inst.ISIN)); err != nil {
					return nil, err
				}
				if updatedListing != nil && listing != nil {
					*listing = *updatedListing
				}
			}
		}
		offset++
	}
	return rowErrs, nil
}

// latestListings builds a listing from every txn of inst, and keeps per exchange the one from the latest execution,
// so the result doesn't depend on row order.
// A txn whose listing is invalid becomes a row error and is added to failed, so getTxns doesn't import it.
func (s *Stocks) latestListings(
	imp *domain.Import,
	offset int,
	inst *domain.Instrument,
	at domain.AssetType,
	txns []*domain.StockTxn,
	failed map[*domain.StockTxn]bool,
) (map[domain.Exchange]*domain.InstrumentListing, []*domain.ImportRowError, error) {
	latest := map[domain.Exchange]*domain.InstrumentListing{}
	rowErrs := []*domain.ImportRowError{}
	for _, t := range txns {
		l, err := domain.NewInstrumentListing(&domain.InstrumentListingParams{
			Instrument:    inst,
			AssetType:     at,
			Exchange:      t.Exchange,
			Symbol:        t.Symbol,
			SymbolRecency: t.ExecutedAt,
		})
		if err != nil {
			rowErr, e := domain.NewImportRowError(&domain.ImportRowErrorParams{
				ImportID:   t.ImportID,
				LineNumber: t.Line,
				Field:      "",
				Code:       INVALID_STOCK_LISTING,
				Message:    getInvalidListingMsg(err),
			})
			if e != nil {
				return nil, nil, fmt.Errorf("%s.%s: new_listing:new_import_row_error, offset: %d: %w: %w", logPrefix, latestListingsLogPrefix, offset, apperr.ErrPermanent, e)
			}
			imp.RowsFailed++
			failed[t] = true
			rowErrs = append(rowErrs, rowErr)
			continue
		}

		if cur, exists := latest[l.Exchange]; !exists || l.SymbolRecency.After(cur.SymbolRecency) {
			latest[l.Exchange] = l
		}
	}
	return latest, rowErrs, nil
}

func (s *Stocks) getTxns(imp *domain.Import, instMap map[string]*domain.Instrument, stockTxns []*domain.StockTxn, failed map[*domain.StockTxn]bool) ([]*domain.StockTradeTxn, []*domain.ImportRowError, error) {
	txns := make([]*domain.StockTradeTxn, 0, len(stockTxns))
	rowErrs := []*domain.ImportRowError{}
	for _, stockTxn := range stockTxns {
		if failed[stockTxn] {
			// Already a row error (invalid listing).
			continue
		}
		inst, exists := instMap[stockTxn.ISIN]
		if !exists {
			// Nothing to do here as NewImportRowError or NewInstrument & NewListing would already be done.
			continue
		}
		txn, err := stockTxn.ToStockTradeTxn(inst)
		if err != nil {
			rowErr, e := domain.NewImportRowError(&domain.ImportRowErrorParams{
				ImportID:   stockTxn.ImportID,
				LineNumber: stockTxn.Line,
				Field:      "",
				Code:       INVALID_TXN,
				Message:    getInvalidTxnMsg(err),
			})
			if e != nil {
				return nil, nil, fmt.Errorf("%s.%s: to_stock_trade_txn:new_import_row_error: %w: %w", logPrefix, getTxnsLogPrefix, apperr.ErrPermanent, err)
			}
			imp.RowsFailed++
			rowErrs = append(rowErrs, rowErr)
			continue
		}
		txns = append(txns, txn)
	}

	return txns, rowErrs, nil
}
