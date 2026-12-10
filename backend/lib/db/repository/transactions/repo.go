package transactionsrepo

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
	logPrefix                                = "repo:Transaction"
	getManyStockTradeDetailsLogPrefix        = "GetManyStockTradeDetails"
	insertManyWithStockTradeDetailsLogPrefix = "InsertManyWithStockTradeDetails"
)

var transactionUniqueKeys = map[string]dberr.UniqueKeyField{
	"PRIMARY":             {Field: "id_user_date", Reason: domain.ErrDuplicateTransaction},
	"uq_txn_id_user_date": {Field: "id_user_date", Reason: domain.ErrDuplicateTransaction},
}

var stockTradeDetailsUniqueKeys = map[string]dberr.UniqueKeyField{
	"uq_stock_trades_order": {Field: "user_id,exchange,trade_date,exchange_order_id", Reason: domain.ErrDuplicateStockTradeDetails},
}

type Transaction struct {
	db  db.DBTX
	now db.Clock
}

func New(db db.DBTX, now db.Clock) *Transaction {
	return &Transaction{
		db:  db,
		now: now,
	}
}

func (r *Transaction) WithTx(tx db.DBTX) *Transaction {
	return &Transaction{
		db:  tx,
		now: r.now,
	}
}

func (r *Transaction) GetManyStockTradeDetails(ctx context.Context, filter *domain.StockTradesOrderFilter) ([]*domain.StockTradeDetails, error) {
	if filter.UserID.IsZero() {
		var ve apperr.ValidationError
		ve.Add("user_id", domain.ErrUserIDRequired)
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getManyStockTradeDetailsLogPrefix, ve)
	}

	cond := mysqldialect.AND(
		table.StockTradeDetails.UserID.EQ(mysqldialect.Blob(filter.UserID.Binary())),
	)

	if filter != nil {
		if len(filter.Exchanges) > 0 {
			exchangesFilter := make([]mysqldialect.Expression, len(filter.Exchanges))
			for i, e := range filter.Exchanges {
				exchangesFilter[i] = mysqldialect.String(string(e))
			}
			cond = cond.AND(table.StockTradeDetails.Exchange.IN(exchangesFilter...))
		}

		if len(filter.TradeDates) > 0 {
			tradeDatesFilter := make([]mysqldialect.Expression, len(filter.TradeDates))
			for i, d := range filter.TradeDates {
				tradeDatesFilter[i] = mysqldialect.DateT(d)
			}
			cond = cond.AND(
				table.StockTradeDetails.TradeDate.IN(tradeDatesFilter...),
			)
		}

		if len(filter.ExchangeOrderIDs) > 0 {
			exchangeOrderIDsFilter := make([]mysqldialect.Expression, len(filter.ExchangeOrderIDs))
			for i, id := range filter.ExchangeOrderIDs {
				exchangeOrderIDsFilter[i] = mysqldialect.String(id)
			}
			cond = cond.AND(
				table.StockTradeDetails.ExchangeOrderID.IN(exchangeOrderIDsFilter...),
			)
		}
	}

	q := mysqldialect.
		SELECT(table.StockTradeDetails.AllColumns).
		FROM(table.StockTradeDetails).
		WHERE(cond).
		ORDER_BY(table.StockTradeDetails.TransactionID)

	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, getManyStockTradeDetailsLogPrefix), q)

	var rows []*model.StockTradeDetails
	if err := q.QueryContext(ctx, r.db, &rows); err != nil {
		return nil, fmt.Errorf("%s.%s: get txns with stock trade details: %w", logPrefix, getManyStockTradeDetailsLogPrefix, dberr.MapError(err))
	}

	out := make([]*domain.StockTradeDetails, len(rows))
	for i, r := range rows {
		out[i] = toStockTradeDetailsDomain(r)
	}

	return out, nil
}

// Must run inside a transaction
func (r *Transaction) InsertManyWithStockTradeDetails(ctx context.Context, txns []*domain.StockTradeTxn) error {
	if len(txns) == 0 {
		return nil
	}

	now := r.now()
	txnRows := make([]*model.Transactions, len(txns))
	stockTradeDetRows := make([]*model.StockTradeDetails, len(txns))
	for i, t := range txns {
		if err := t.Validate(); err != nil {
			return fmt.Errorf("%s.%s: %w: txn[%d]: %w", logPrefix, insertManyWithStockTradeDetailsLogPrefix, domain.ErrStockTradeTxnInvalid, i, err)
		}

		txnRows[i] = toTransactionsModel(t.Transaction)
		stockTradeDetRows[i] = toStockTradeDetailsModel(t.StockTrade)
		txnRows[i].CreatedAt, txnRows[i].UpdatedAt = now, now
		stockTradeDetRows[i].CreatedAt, stockTradeDetRows[i].UpdatedAt = now, now
	}

	q := table.Transactions.
		INSERT(table.Transactions.AllColumns).MODELS(txnRows)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, insertManyWithStockTradeDetailsLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return fmt.Errorf("%s.%s: insert transactions: %w", logPrefix, insertManyWithStockTradeDetailsLogPrefix, dberr.MapWriteError(err, transactionUniqueKeys))
	}

	q = table.StockTradeDetails.
		INSERT(table.StockTradeDetails.AllColumns).MODELS(stockTradeDetRows)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, insertManyWithStockTradeDetailsLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return fmt.Errorf("%s.%s: insert stock trade details: %w", logPrefix, insertManyWithStockTradeDetailsLogPrefix, dberr.MapWriteError(err, stockTradeDetailsUniqueKeys))
	}

	for i, t := range txns {
		t.CreatedAt, t.UpdatedAt = txnRows[i].CreatedAt, txnRows[i].UpdatedAt
		t.StockTrade.CreatedAt = stockTradeDetRows[i].CreatedAt
		t.StockTrade.UpdatedAt = stockTradeDetRows[i].UpdatedAt
	}

	return nil
}
