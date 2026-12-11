package httpuploadshandler

import (
	"coderchirag/folio-tracker/lib/domain"
	"time"
)

type ImportJobStatusRes struct {
	Job    *JobStatusRes    `json:"job"`
	Import *ImportStatusRes `json:"import"`
}

type JobStatusRes struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type ImportStatusRes struct {
	ID            string                `json:"id"`
	Status        string                `json:"status"`
	RowsTotal     *uint32               `json:"rowsTotal,omitempty"`
	RowsProcessed *uint32               `json:"rowsProcessed,omitempty"`
	RowsImported  *uint32               `json:"rowsImported,omitempty"`
	RowsDuplicate *uint32               `json:"rowsDuplicate,omitempty"`
	ErrorCode     string                `json:"errCode,omitempty"`
	ErrMsg        string                `json:"errMsg,omitempty"`
	StartedAt     *time.Time            `json:"startedAt,omitempty"`
	FinishedAt    *time.Time            `json:"finishedAt,omitempty"`
	RowErrors     []*ImportRowErrorsRes `json:"rowErrors,omitempty"`
}

type ImportRowErrorsRes struct {
	LineNumber uint32 `json:"lineNumber,omitempty"`
	Field      string `json:"field,omitempty"`
	Code       string `json:"code,omitempty"`
	Msg        string `json:"msg,omitempty"`
}

func (j *ImportJobStatusRes) FromDomain(d *domain.ImportJob) *ImportJobStatusRes {
	s := &ImportJobStatusRes{
		Job: &JobStatusRes{
			ID:     d.Job.ID.String(),
			Status: d.Job.Status.String(),
		},
		Import: &ImportStatusRes{
			ID:     d.Import.ID.String(),
			Status: d.Import.Status.String(),

			ErrorCode: d.Import.ErrorCode,
			ErrMsg:    d.Import.ErrorMsg,

			RowErrors: make([]*ImportRowErrorsRes, len(d.Import.RowErrors)),
		},
	}

	if d.Import.Status.IsTerminal() {
		s.Import.RowsTotal = d.Import.RowsTotal
		s.Import.RowsProcessed = &d.Import.RowsProcessed
		s.Import.RowsImported = &d.Import.RowsImported
		s.Import.RowsDuplicate = &d.Import.RowsDuplicate
	}

	if !d.Import.StartedAt.IsZero() {
		s.Import.StartedAt = &d.Import.StartedAt
	}
	if !d.Import.FinishedAt.IsZero() {
		s.Import.FinishedAt = &d.Import.FinishedAt
	}

	for i, re := range d.Import.RowErrors {
		s.Import.RowErrors[i] = &ImportRowErrorsRes{
			LineNumber: re.LineNumber,
			Field:      re.Field,
			Code:       re.Field,
			Msg:        re.Message,
		}
	}

	return s
}
