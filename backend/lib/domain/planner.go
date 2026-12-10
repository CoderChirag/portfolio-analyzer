package domain

import "context"

type StockTradeWriter interface {
	GetManyStockTradeDetails(ctx context.Context, f *StockTradesOrderFilter) ([]*StockTradeDetails, error)
	InsertManyWithStockTradeDetails(ctx context.Context, txns []*StockTradeTxn) error
}

type PlanRepos struct {
	StockTrades StockTradeWriter
}

type Planner interface {
	Implement(ctx context.Context, r *PlanRepos) error
}
