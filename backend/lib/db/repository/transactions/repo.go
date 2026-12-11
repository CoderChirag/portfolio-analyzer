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
	db db.DBTX
}

func New(db db.DBTX) *Transaction {
	return &Transaction{
		db: db,
	}
}

func (r *Transaction) WithTx(tx db.DBTX) *Transaction {
	return &Transaction{
		db: tx,
	}
}

func (r *Transaction) GetManyStockTradeDetails(ctx context.Context, filter *domain.StockTradesOrderFilter) ([]*domain.StockTradeDetails, error) {
	if filter.UserID.IsZero() {
		var ve apperr.ValidationError
		ve.Add("user_id", domain.ErrUserIDRequired)
		return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, getManyStockTradeDetailsLogPrefix, ve)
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

	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:query", logPrefix, getManyStockTradeDetailsLogPrefix), q)

	var rows []*model.StockTradeDetails
	if err := q.QueryContext(ctx, r.db, &rows); err != nil {
		return nil, fmt.Errorf("%s.%s: query: %w", logPrefix, getManyStockTradeDetailsLogPrefix, dberr.MapError(err))
	}

	out := make([]*domain.StockTradeDetails, len(rows))
	for i, r := range rows {
		out[i] = toStockTradeDetailsDomain(r)
	}

	return out, nil
}

// Must run inside a transaction
func (r *Transaction) InsertManyWithStockTradeDetails(ctx context.Context, txns []*domain.StockTradeTxn) ([]*domain.StockTradeTxn, error) {
	if len(txns) == 0 {
		return nil, nil
	}

	txnsMap := map[string]*domain.StockTradeTxn{}
	txnIds := []mysqldialect.Expression{}
	txnRows := make([]*model.Transactions, len(txns))
	stockTradeDetRows := make([]*model.StockTradeDetails, len(txns))
	for i, t := range txns {
		if err := t.Validate(); err != nil {
			return nil, fmt.Errorf("%s.%s: %w: txn[%d] validate: %w", logPrefix, insertManyWithStockTradeDetailsLogPrefix, domain.ErrStockTradeTxnInvalid, i, err)
		}

		txnRows[i] = toTransactionsModel(t.Transaction)
		stockTradeDetRows[i] = toStockTradeDetailsModel(t.StockTrade)
		txnsMap[t.ID.String()] = t
		txnIds = append(txnIds, mysqldialect.Blob(t.ID.Binary()))
	}

	q := table.Transactions.
		INSERT(table.Transactions.AllColumns.Except(
			table.Transactions.CreatedAt,
			table.Transactions.UpdatedAt,
		)).MODELS(txnRows)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert_txns", logPrefix, insertManyWithStockTradeDetailsLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return nil, fmt.Errorf("%s.%s: insert txns: %w", logPrefix, insertManyWithStockTradeDetailsLogPrefix, dberr.MapWriteError(err, transactionUniqueKeys))
	}

	q = table.StockTradeDetails.
		INSERT(table.StockTradeDetails.AllColumns.Except(
			table.StockTradeDetails.CreatedAt,
			table.StockTradeDetails.UpdatedAt,
		)).MODELS(stockTradeDetRows)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert_stock_trade_details", logPrefix, insertManyWithStockTradeDetailsLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return nil, fmt.Errorf("%s.%s: insert stock trade details: %w", logPrefix, insertManyWithStockTradeDetailsLogPrefix, dberr.MapWriteError(err, stockTradeDetailsUniqueKeys))
	}

	q3 := mysqldialect.SELECT(
		table.Transactions.AllColumns,
		table.StockTradeDetails.AllColumns,
	).FROM(table.Transactions.LEFT_JOIN(
		table.StockTradeDetails,
		table.Transactions.ID.EQ(table.StockTradeDetails.TransactionID),
	)).WHERE(
		table.Transactions.ID.IN(txnIds...),
	)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, insertManyWithStockTradeDetailsLogPrefix), q3)

	var reloaded []struct {
		*model.Transactions
		StockTrade *model.StockTradeDetails
	}
	if err := q3.QueryContext(ctx, r.db, &reloaded); err != nil {
		return nil, fmt.Errorf("%s.%s: reload: %w", logPrefix, insertManyWithStockTradeDetailsLogPrefix, dberr.MapError(err))
	}

	out := []*domain.StockTradeTxn{}
	for _, t := range reloaded {
		txn := txnsMap[t.ID.String()]
		if txn != nil {
			out = append(out, &domain.StockTradeTxn{
				TransactionType: txn.TransactionType,
				AssetType:       txn.AssetType,
				Instrument:      txn.Instrument,
				Transaction:     toTransactionsDomain(t.Transactions),
				StockTrade:      toStockTradeDetailsDomain(t.StockTrade),
			})
		}
	}

	return out, nil
}
