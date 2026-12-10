package stocksgroww

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"context"
)

const (
	logPrefix          = "provider:Groww"
	parseTxnsLogPrefix = "ParseTxns"
)

type Groww struct {
	parser   Parser
	registry *Registry
}

func New(parser Parser, reg *Registry) *Groww {
	return &Groww{
		parser:   parser,
		registry: reg,
	}
}

func (s *Groww) DataSource() domain.DataSourceCode {
	return domain.SourceGroww
}

// Returns stock txns and import error details in case of success
// Returns import error details and error both in case of failures
func (s *Groww) ParseTxns(ctx context.Context, imp *domain.ImportWithFile) ([]*domain.StockTxn, []*domain.ImportRowError, error) {
	out := make([]*domain.StockTxn, 0)

	if s.parser == nil {
		return out, nil, populateErrDetToImp(imp.Import, true, parseTxnsLogPrefix, ErrParserNotFound)
	}

	tableData, err := s.parser.Parse(ctx, imp.File.Content, imp.File.ContentType)
	if err != nil {
		if ctx.Err() != nil {
			return out, nil, populateErrDetToImp(imp.Import, false, parseTxnsLogPrefix, err)
		}
		if e := populateVEToImp(err, imp.Import); e != nil {
			return out, nil, populateErrDetToImp(imp.Import, true, parseTxnsLogPrefix, e)
		}
		return out, nil, nil
	}

	headersFound := false
	var headersRowIdx int
	txns := newTxns()
	for i, row := range tableData.Rows {
		select {
		case <-ctx.Done():
			return out, nil, populateErrDetToImp(imp.Import, false, parseTxnsLogPrefix, ctx.Err())
		default:
		}

		found, err := txns.parseHeadersRow(row)
		if err != nil {
			if e := populateVEToImp(err, imp.Import); e != nil {
				return out, nil, populateErrDetToImp(imp.Import, true, parseTxnsLogPrefix, e)
			}
			return out, nil, nil
		}
		if found {
			headersFound = true
			headersRowIdx = i
			break
		}
	}
	if !headersFound {
		var ve apperr.ValidationError
		ve.Add("file", ErrHeadersNotFound)
		populateVEToImp(ve, imp.Import)
		return out, nil, nil
	}
	// A file with headers and no data rows is a valid, empty import.
	imp.RowsTotal = new(uint32)

	ds, exists := s.registry.DataSource.ByCode(s.DataSource())
	if !exists {
		return nil, nil, populateErrDetToImp(imp.Import, true, parseTxnsLogPrefix, ErrDataSourceIDNotFound)
	}

	rowErrs := []*domain.ImportRowError{}
	for i := headersRowIdx + 1; i < len(tableData.Rows); i++ {
		select {
		case <-ctx.Done():
			return out, nil, populateErrDetToImp(imp.Import, false, parseTxnsLogPrefix, ctx.Err())
		default:
		}

		row := tableData.Rows[i]
		txn, impErrs, err := txns.parseRow(row, imp.Import, ds.ID, s.registry)
		if err != nil {
			imp.RowsTotal = nil
			return out, nil, populateErrDetToImp(imp.Import, true, parseTxnsLogPrefix, err)
		} else if len(impErrs) > 0 {
			imp.ErrorCode = ROW_ERR
			imp.ErrorMsg = ErrRowsFailed.Error()
			imp.RowsFailed++
			rowErrs = append(rowErrs, impErrs...)
		} else {
			if txn != nil {
				out = append(out, txn)
			}
		}
		*imp.RowsTotal++
		imp.RowsProcessed++
	}

	return out, rowErrs, nil
}
