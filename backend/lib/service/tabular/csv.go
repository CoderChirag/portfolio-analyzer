package tabular

import (
	"coderchirag/folio-tracker/lib/domain"
	"context"
)

const (
	parseCSVLogPrefix = "parseCSV"
)

func (t *Tabular) parseCSV(ctx context.Context, content []byte) (*domain.TableData, error) {
	// TODO: Implement CSV Parsing. Returns error until this is not implemented
	return nil, domain.ErrImportFileContentTypeNotSupported
}
