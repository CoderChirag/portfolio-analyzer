package stocksgroww

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"coderchirag/folio-tracker/lib/utils"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	parseRowLogPrefix     = "parseRow"
	toStockOrderLogPrefix = "toStockOrder"

	txnsColumnStockName       = "stock_name"
	txnsColumnSymbol          = "symbol"
	txnsColumnISIN            = "isin"
	txnsColumnType            = "type"
	txnsColumnQuantity        = "quantity"
	txnsColumnAmount          = "value"
	txnsColumnExchange        = "exchange"
	txnsColumnExchangeOrderID = "exchange_order_id"
	txnsColumnExecutedAt      = "execution_date_and_time"
	txnsColumnOrderStatus     = "order_status"

	txnStockNameNull  = "null"
	txnStatusExecuted = "executed"

	txnETFNameSubString = "etf"
	txnTypeBuy          = "buy"
	txnTypeSell         = "sell"
	txnExchangeNSE      = "nse"
	txnExchangeBSE      = "bse"

	// Go time layout
	// 02: signifies day, 01: signifies month
	// 2006: year, 03: hour, 04: minute, PM: AM/PM
	txnsTimeLayout    = "02-01-2006 03:04 PM"
	txnsTimeLayoutMsg = "DD-MM-YYYY HH:MM AM"
)

type txns struct {
	headers map[string]string //header to column ref map
	colMap  map[string]string //column ref to header map
}

func newTxns() *txns {
	return &txns{
		headers: map[string]string{
			txnsColumnStockName:       "",
			txnsColumnSymbol:          "",
			txnsColumnISIN:            "",
			txnsColumnType:            "",
			txnsColumnQuantity:        "",
			txnsColumnAmount:          "",
			txnsColumnExchange:        "",
			txnsColumnExchangeOrderID: "",
			txnsColumnExecutedAt:      "",
			txnsColumnOrderStatus:     "",
		},
		colMap: map[string]string{},
	}
}

func (o *txns) parseHeadersRow(row *domain.Row) (found bool, err error) {
	// Skip errored rows for headers parsing
	if row.Err != nil {
		return false, nil
	}

	found = false
	for _, c := range row.Cells {
		cellName := utils.NormalizeName(c.Value)
		if _, ok := o.headers[cellName]; ok {
			found = true
			o.headers[cellName] = c.Ref
			o.colMap[c.Ref] = cellName
		}
	}

	missingHeaders := o.missingHeaders()
	if found && len(missingHeaders) > 0 {
		var errs apperr.ValidationError
		errs.Add(strings.Join(missingHeaders, ", "), ErrMissingHeaders)
		return found, errs
	}

	return found, nil
}

// All nil (txn, rowErr & err) return values signifies the row needs to be skipped.
// Returns non-nil err for parsing error,
// only exception is a ValidationErr returned on missing headers,
// which should never be hit if the order of parsing is correct by the caller.
// Returns non-nil rowErr for row-based error.
func (o *txns) parseRow(row *domain.Row, imp *domain.Import, dsID domain.DataSourceID, reg *Registry) (*domain.StockTxn, []*domain.ImportRowError, error) {
	var errs apperr.ValidationError
	missingHeaders := o.missingHeaders()
	if len(missingHeaders) > 0 {
		errs.Add(strings.Join(missingHeaders, ", "), ErrMissingHeaders)
		return nil, nil, errs
	}

	if row.Err != nil {
		rowErr, err := buildRowError(&domain.ImportRowErrorParams{
			ImportID:   imp.ID,
			LineNumber: row.Line,
			Field:      "",
			Code:       ROW_INVALID,
			Message:    ErrInvalidRow.Error(),
		})
		if err != nil {
			return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, parseRowLogPrefix, err)
		}
		return nil, []*domain.ImportRowError{rowErr}, nil
	}

	m := map[string]*domain.Cell{}
	for _, c := range row.Cells {
		if h, ok := o.colMap[c.Ref]; ok {
			c.Value = strings.TrimSpace(c.Value)
			m[h] = c
		}
	}

	if o.shouldSkip(m) {
		return nil, nil, nil // all-nil = skip, per the function's contract
	}

	missing := o.missingColumns(m)
	if len(missing) > 0 {
		rowErr, err := buildRowError(&domain.ImportRowErrorParams{
			ImportID:   imp.ID,
			LineNumber: row.Line,
			Field:      strings.Join(missing, ", "),
			Code:       COLUMNS_MISSING,
			Message:    fmt.Errorf("%w: %s", ErrMissingColumns, strings.Join(missing, ", ")).Error(),
		})
		if err != nil {
			return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, parseRowLogPrefix, err)
		}
		return nil, []*domain.ImportRowError{rowErr}, nil
	}

	txn, rowErrs, err := o.toStockTxn(m, imp, dsID, reg)
	if err != nil {
		return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, parseRowLogPrefix, err)
	}

	return txn, rowErrs, nil
}

// shouldSkip reports whether a row is valid but must be ignored:
// bonds (stock name "null") and orders that weren't executed.
// It only looks at cells that are present; absent cells are left to missingColumns.
func (o *txns) shouldSkip(m map[string]*domain.Cell) bool {
	if c, ok := m[txnsColumnStockName]; ok && strings.EqualFold(c.Value, txnStockNameNull) {
		return true
	}
	if c, ok := m[txnsColumnOrderStatus]; ok && c.Value != "" && !strings.EqualFold(c.Value, txnStatusExecuted) {
		return true
	}
	return false
}

func (o *txns) toStockTxn(m map[string]*domain.Cell, imp *domain.Import, dsID domain.DataSourceID, reg *Registry) (*domain.StockTxn, []*domain.ImportRowError, error) {
	var rowErrs []*domain.ImportRowError
	txn := &domain.StockTxn{
		UserID:       imp.UserID,
		DataSourceID: dsID,
		ImportID:     imp.ID,
	}
	for h, c := range m {
		txn.Line = c.RowLine
		var errMsg string
		switch h {
		case txnsColumnStockName:
			// If name contains ETF, asset type is ETF, else STOCK
			acode := domain.AssetStock
			if utils.ContainsWord(strings.ToLower(c.Value), txnETFNameSubString) {
				acode = domain.AssetETF
			}
			at, exists := reg.AssetType.ByCode(acode)
			if !exists {
				return nil, nil, fmt.Errorf("%s.%s: %w: %s", logPrefix, toStockOrderLogPrefix, ErrAssetTypeNotFound, string(acode))
			}

			txn.StockName = c.Value
			txn.AssetType = at
		case txnsColumnSymbol:
			txn.Symbol = c.Value
		case txnsColumnISIN:
			txn.ISIN = c.Value
		case txnsColumnType:
			var txnType domain.TransactionTypeCode
			if strings.ToLower(c.Value) == txnTypeBuy {
				txnType = domain.TxnBuy
			} else if strings.ToLower(c.Value) == txnTypeSell {
				txnType = domain.TxnSell
			} else {
				errMsg = ErrInvalidTxnType.Error()
				break // breaks out of switch/case, not the loop
			}

			tt, exists := reg.TransactionType.ByCode(txnType)
			if !exists {
				return nil, nil, fmt.Errorf("%s.%s: %w: %s", logPrefix, toStockOrderLogPrefix, ErrTxnTypeNotFound, string(txnType))
			}
			txn.Type = tt
		case txnsColumnQuantity:
			qty, err := decimal.NewFromString(c.Value)
			if err != nil {
				errMsg = ErrDecimalParse.Error()
				break // breaks out of switch/case, not the loop
			}

			txn.Qty = qty
		case txnsColumnAmount:
			amount, err := decimal.NewFromString(c.Value)
			if err != nil {
				errMsg = ErrDecimalParse.Error()
				break // breaks out of switch/case, not the loop
			}

			txn.Amount = amount
			txn.Currency = domain.CurrencyINR
		case txnsColumnExchange:
			if strings.ToLower(c.Value) == txnExchangeNSE {
				txn.Exchange = domain.ExchangeNSE
			} else if strings.ToLower(c.Value) == txnExchangeBSE {
				txn.Exchange = domain.ExchangeBSE
			} else {
				errMsg = ErrInvalidExchange.Error()
				break // breaks out of switch/case, not the loop
			}
		case txnsColumnExchangeOrderID:
			txn.ExchangeOrderID = c.Value
		case txnsColumnExecutedAt:
			executedAt, err := utils.ParseTimeWithIST(txnsTimeLayout, c.Value)
			if err != nil {
				errMsg = fmt.Errorf("%w: expected format: %s", ErrTimeParse, txnsTimeLayoutMsg).Error()
				break // breaks out of switch/case, not the loop
			}

			txn.ExecutedAt = executedAt
		}

		p := &domain.ImportRowErrorParams{
			ImportID:   imp.ID,
			LineNumber: c.RowLine,
			Field:      h,
			Code:       FIELD_INVALID,
		}

		if errMsg != "" {
			p.Message = errMsg
		} else if c.Value == "" {
			p.Message = ErrInvalidValue.Error()
		} else {
			continue
		}

		rowErr, err := buildRowError(p)
		if err != nil {
			return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, toStockOrderLogPrefix, err)
		}
		rowErrs = append(rowErrs, rowErr)
	}

	if err := txn.Validate(); err != nil {
		p := &domain.ImportRowErrorParams{
			ImportID:   imp.ID,
			LineNumber: txn.Line,
			Field:      "",
			Code:       ROW_INVALID,
			Message:    err.Error(),
		}

		if apperr.IsValidation(err) {
			fields, e := utils.UnwrapValidationError(err)
			p.Field = fields
			p.Message = e.Error()
		}

		rowErr, e := buildRowError(p)
		if e != nil {
			return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, toStockOrderLogPrefix, e)
		}
		rowErrs = append(rowErrs, rowErr)
	}

	return txn, rowErrs, nil
}

func (o *txns) missingHeaders() []string {
	missing := []string{}
	for k, v := range o.headers {
		if v == "" {
			missing = append(missing, k)
		}
	}
	return missing
}

func (o *txns) missingColumns(m map[string]*domain.Cell) []string {
	colMap := map[string]bool{}
	for h := range o.headers {
		colMap[h] = false
	}

	for h := range m {
		if _, ok := colMap[h]; ok {
			colMap[h] = true
		}
	}

	missing := []string{}
	for h, v := range colMap {
		if !v {
			missing = append(missing, h)
		}
	}

	return missing
}
