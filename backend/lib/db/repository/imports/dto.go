package importsrepo

import (
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/model"
	"coderchirag/folio-tracker/lib/domain"
)

func toImportModel(d *domain.Import) *model.Imports {
	imp := &model.Imports{
		ID:           d.ID,
		UserID:       d.UserID,
		DataSourceID: d.DataSourceID,
		Kind:         d.Kind,
		FileName:     d.FileName,
		FileSize:     d.FileSize,
		FileSha256:   d.FileSHA256,
		Status:       d.Status,

		RowsTotal:     d.RowsTotal,
		RowsProcessed: d.RowsProcessed,
		RowsImported:  d.RowsImported,
		RowsDuplicate: d.RowsDuplicate,
		RowsFailed:    d.RowsFailed,

		CreatedAt: d.CreatedAt,
		UpdatedAt: d.UpdatedAt,
	}

	if d.ErrorCode != "" {
		imp.ErrorCode = &d.ErrorCode
	}
	if d.ErrorMsg != "" {
		imp.ErrorMsg = &d.ErrorMsg
	}
	if !d.StartedAt.IsZero() {
		imp.StartedAt = &d.StartedAt
	}
	if !d.FinishedAt.IsZero() {
		imp.FinishedAt = &d.FinishedAt
	}
	return imp
}

func toImportDomain(m *model.Imports) *domain.Import {
	d := &domain.Import{
		ID:            m.ID,
		UserID:        m.UserID,
		DataSourceID:  m.DataSourceID,
		Kind:          m.Kind,
		FileName:      m.FileName,
		FileSize:      m.FileSize,
		FileSHA256:    m.FileSha256,
		Status:        m.Status,
		RowsTotal:     m.RowsTotal,
		RowsProcessed: m.RowsProcessed,
		RowsImported:  m.RowsImported,
		RowsDuplicate: m.RowsDuplicate,
		RowsFailed:    m.RowsFailed,

		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}

	if m.ErrorCode != nil {
		d.ErrorCode = *m.ErrorCode
	}
	if m.ErrorMsg != nil {
		d.ErrorMsg = *m.ErrorMsg
	}
	if m.StartedAt != nil {
		d.StartedAt = *m.StartedAt
	}
	if m.FinishedAt != nil {
		d.FinishedAt = *m.FinishedAt
	}
	return d
}

func toImportFileModel(d *domain.ImportFile) *model.ImportFiles {
	return &model.ImportFiles{
		ImportID:    d.ImportID,
		ContentType: d.ContentType,
		Content:     d.Content,
		CreatedAt:   d.CreatedAt,
	}
}

func toImportFileDomain(m *model.ImportFiles) *domain.ImportFile {
	return &domain.ImportFile{
		ImportID:    m.ImportID,
		ContentType: m.ContentType,
		Content:     m.Content,
		CreatedAt:   m.CreatedAt,
	}
}

func toImportRowErrorsModel(d *domain.ImportRowError) *model.ImportRowErrors {
	m := &model.ImportRowErrors{
		ID:         d.ID,
		ImportID:   d.ImportID,
		LineNumber: d.LineNumber,

		Code:      d.Code,
		Message:   d.Message,
		RawRow:    d.RawRow,
		CreatedAt: d.CreatedAt,
	}

	if d.Field != "" {
		m.Field = &d.Field
	}

	return m
}

func toIDUserAndStatusDomain(m *model.Imports) *domain.ImportIDUserAndStatus {
	return &domain.ImportIDUserAndStatus{
		ID:     m.ID,
		UserID: m.UserID,
		Status: m.Status,
	}
}
