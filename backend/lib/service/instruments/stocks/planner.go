package stocks

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"
)

const (
	txnsPlannerLogPrefix = "instrument:stocks:txnsPlanner"
	implementLogPrefix   = "Implement"
)

type txnsPlanner struct {
	batchSize int
	txns      []*domain.StockTradeTxn
	imp       *domain.Import
}

type txnsPlannerParams struct {
	BatchSize int
	Txns      []*domain.StockTradeTxn
	Import    *domain.Import
}

func newImportTxnsPlanner(p *txnsPlannerParams) *txnsPlanner {
	return &txnsPlanner{
		batchSize: p.BatchSize,
		txns:      p.Txns,
		imp:       p.Import,
	}
}

// Must be run inside a transaction
func (p *txnsPlanner) Implement(ctx context.Context, r *domain.PlanRepos) error {
	var ve apperr.ValidationError
	if r.StockTrades == nil {
		ve.Add("sotck trades writer", fmt.Errorf("%s.%s: %w", txnsPlannerLogPrefix, implementLogPrefix, ErrNoStockTradesWriter))
		return ve
	}

	p.imp.RowsImported, p.imp.RowsDuplicate = 0, 0
	if len(p.txns) == 0 {
		return nil
	}

	offset := 0

	seen := map[tradeKey]struct{}{} // file-level, across batches
	for chunk := range slices.Chunk(p.txns, p.batchSize) {
		tradeDates := map[time.Time]bool{}
		exchanges := map[domain.Exchange]bool{}
		orderIDs := map[string]bool{}

		// 1. file-level dedupe
		fileUnique := []*domain.StockTradeTxn{}
		for _, txn := range chunk {
			k := keyOf(txn.StockTrade.TradeDate, txn.StockTrade.Exchange, txn.StockTrade.ExchangeOrderID)
			if _, dup := seen[k]; dup {
				p.imp.RowsDuplicate++
				continue
			}
			seen[k] = struct{}{}
			fileUnique = append(fileUnique, txn)

			tradeDates[txn.StockTrade.TradeDate] = true
			exchanges[txn.StockTrade.Exchange] = true
			orderIDs[txn.StockTrade.ExchangeOrderID] = true
		}

		var err error
		stockTradeDetails := []*domain.StockTradeDetails{}
		if len(orderIDs) > 0 {
			stockTradeDetails, err = r.StockTrades.GetManyStockTradeDetails(ctx,
				&domain.StockTradesOrderFilter{
					UserID:           p.imp.UserID,
					Exchanges:        slices.Collect(maps.Keys(exchanges)),
					TradeDates:       slices.Collect(maps.Keys(tradeDates)),
					ExchangeOrderIDs: slices.Collect(maps.Keys(orderIDs)),
				},
			)
			if err != nil {
				return fmt.Errorf("%s.%s: get many stock trade details, offset: %d: %w", txnsPlannerLogPrefix, implementLogPrefix, offset, err)
			}
		}

		// 2. DB-level dedupe, against DB results only
		existing := map[tradeKey]struct{}{}
		for _, t := range stockTradeDetails {
			existing[keyOf(t.TradeDate, t.Exchange, t.ExchangeOrderID)] = struct{}{}
		}

		toInsert := []*domain.StockTradeTxn{}
		for _, txn := range fileUnique {
			if _, dup := existing[keyOf(txn.StockTrade.TradeDate, txn.StockTrade.Exchange, txn.StockTrade.ExchangeOrderID)]; dup {
				p.imp.RowsDuplicate++
				continue
			}
			toInsert = append(toInsert, txn)
		}
		p.imp.RowsImported += uint32(len(toInsert))

		if len(toInsert) == 0 {
			continue
		}

		// Planner.Implement is only called in a txn. No need of a separate txn here.
		if _, err = r.StockTrades.InsertManyWithStockTradeDetails(ctx, toInsert); err != nil {
			return fmt.Errorf("%s.%s: insert many with stock trade details, offset: %d: %w", txnsPlannerLogPrefix, implementLogPrefix, offset, err)
		}

		offset++
	}

	return nil
}
