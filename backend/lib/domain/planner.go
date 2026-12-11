package domain

import "context"

type StockTradeWriter interface {
	GetManyStockTradeDetails(ctx context.Context, f *StockTradesOrderFilter) ([]*StockTradeDetails, error)
	// Must run inside a transaction
	InsertManyWithStockTradeDetails(ctx context.Context, txns []*StockTradeTxn) ([]*StockTradeTxn, error)
}

type PlanRepos struct {
	StockTrades StockTradeWriter
}

type Planner interface {
	// Must run inside a transaction
	Implement(ctx context.Context, r *PlanRepos) error
}
