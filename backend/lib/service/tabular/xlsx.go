package tabular

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"fmt"

	"github.com/thedatashed/xlsxreader"
)

const (
	parseXLSXLogPrefix = "parseXLSX"
)

func (t *Tabular) parseXLSX(ctx context.Context, content []byte) (*domain.TableData, error) {
	file, err := xlsxreader.NewReader(content)
	if err != nil {
		var errs apperr.ValidationError
		errs.Add("file", apperr.ErrInvalidFile)
		return nil, fmt.Errorf("%s.%s: %w: %w", logPrefix, parseXLSXLogPrefix, errs.Err(), err)
	}
	if len(file.Sheets) == 0 {
		var errs apperr.ValidationError
		errs.Add("sheets", ErrNoSheet)
		return nil, fmt.Errorf("%s:%s: %w", logPrefix, parseXLSXLogPrefix, errs.Err())
	}

	// TODO: pass this in a better way
	s := ctx.Value(domain.SheetNameKey)
	sheetName, _ := s.(string)
	if sheetName == "" {
		sheetName = file.Sheets[0]
	}

	data := &domain.TableData{
		Rows: make([]*domain.Row, 0),
	}
	ch := file.ReadRows(sheetName)
	for r := range ch {
		select {
		case <-ctx.Done():
			go func() {
				for range ch {
				}
			}()
			return nil, fmt.Errorf("%s.%s: %w", logPrefix, parseXLSXLogPrefix, ctx.Err())
		default:
			row := &domain.Row{
				Err:   r.Error,
				Line:  uint32(r.Index),
				Cells: make([]*domain.Cell, 0),
			}

			for _, c := range r.Cells {
				row.Cells = append(row.Cells, &domain.Cell{
					RowLine: uint32(c.Row),
					Ref:     c.Column,
					Value:   c.Value,
				})
			}

			data.Rows = append(data.Rows, row)
		}
	}

	return data, nil
}
