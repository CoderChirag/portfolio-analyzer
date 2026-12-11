package transactionsrepo

import (
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/model"
	"coderchirag/folio-tracker/lib/domain"
)

func toStockTradeDetailsDomain(m *model.StockTradeDetails) *domain.StockTradeDetails {
	if m == nil {
		return nil
	}

	return &domain.StockTradeDetails{
		TransactionID:   m.TransactionID,
		UserID:          m.UserID,
		TradeDate:       m.TradeDate,
		Exchange:        m.Exchange,
		ExchangeOrderID: m.ExchangeOrderID,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}

func toStockTradeDetailsModel(d *domain.StockTradeDetails) *model.StockTradeDetails {
	if d == nil {
		return nil
	}

	return &model.StockTradeDetails{
		TransactionID:   d.TransactionID,
		UserID:          d.UserID,
		TradeDate:       d.TradeDate,
		Exchange:        d.Exchange,
		ExchangeOrderID: d.ExchangeOrderID,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func toTransactionsModel(d *domain.Transaction) *model.Transactions {
	if d == nil {
		return nil
	}

	m := &model.Transactions{
		ID:                d.ID,
		UserID:            d.UserID,
		DataSourceID:      d.DataSourceID,
		InstrumentID:      d.InstrumentID,
		TransactionTypeID: d.TransactionTypeID,

		TradeDate: d.TradeDate,

		Quantity: d.Quantity,
		Amount:   d.Amount,

		Currency:  d.Currency,
		CreatedAt: d.CreatedAt,
		UpdatedAt: d.UpdatedAt,
	}

	if !d.ImportID.IsZero() {
		m.ImportID = &d.ImportID
	}

	if !d.ExecutedAt.IsZero() {
		m.ExecutedAt = &d.ExecutedAt
	}

	if !d.Price.IsZero() {
		m.Price = &d.Price
	}

	return m
}

func toTransactionsDomain(m *model.Transactions) *domain.Transaction {
	if m == nil {
		return nil
	}

	d := &domain.Transaction{
		ID:                m.ID,
		UserID:            m.UserID,
		DataSourceID:      m.DataSourceID,
		InstrumentID:      m.InstrumentID,
		TransactionTypeID: m.TransactionTypeID,

		TradeDate: m.TradeDate,

		Quantity: m.Quantity,
		Amount:   m.Amount,

		Currency:  m.Currency,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}

	if m.ImportID != nil {
		d.ImportID = *m.ImportID
	}
	if m.ExecutedAt != nil {
		d.ExecutedAt = *m.ExecutedAt
	}
	if m.Price != nil {
		d.Price = *m.Price
	}

	return d
}
