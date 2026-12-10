package tabular

import (
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"fmt"
)

type Tabular struct{}

const (
	logPrefix      = "service:tabular"
	parseLogPrefix = "Parse"
)

func New() *Tabular {
	return &Tabular{}
}

func (t *Tabular) Parse(ctx context.Context, content []byte, contentType domain.ContentType) (*domain.TableData, error) {
	switch contentType {
	case domain.ContentTypeXLSX:
		return t.parseXLSX(ctx, content)
	case domain.ContentTypeCSV:
		return t.parseCSV(ctx, content)
	default:
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, parseLogPrefix, ErrContentTypeNotSupported)
	}
}
