package assetshandler

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"errors"
	"fmt"
	"slices"
)

const (
	logPrefix                = "service:AssetsHandler"
	importLogPrefix          = "Import"
	getImportStatusPrefix    = "GetImportStatus"
	getImportStatusLogPrefix = "GetImportStatus"
)

type AssetsHandler struct {
	instruments []Instrument
	repos       *TxRepos
	transactor  Transactor
}

func New(instruments []Instrument, repos *TxRepos, transactor Transactor) *AssetsHandler {
	return &AssetsHandler{
		instruments: instruments,
		repos:       repos,
		transactor:  transactor,
	}
}

func (s *AssetsHandler) getInstrument(a domain.AssetTypeCode) Instrument {
	for _, i := range s.instruments {
		if slices.Contains(i.AssetType(), a) {
			return i
		}
	}
	return nil
}

func (s *AssetsHandler) Import(ctx context.Context, p *domain.ImportParams, contentType domain.ContentType) (*domain.ImportJob, error) {
	imp, err := domain.NewImport(p)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: new import: %w", logPrefix, importLogPrefix, err)
	}

	impFile, err := domain.NewImportFile(
		&domain.ImportFileParams{
			Import:      imp,
			ContentType: contentType,
			Content:     p.Content,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: new import_file: %w", logPrefix, importLogPrefix, err)
	}

	impJob, err := domain.NewImportJob(imp, p.RequestID)
	if err != nil {
		// Unwapping error to make every error a 500 here
		return nil, fmt.Errorf("%s.%s: new import_job: %s", logPrefix, importLogPrefix, err.Error())
	}

	var j *domain.Job
	var i *domain.ImportWithFile
	if err := s.transactor.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
		i, err = r.Imports.Create(ctx, &domain.ImportWithFile{
			Import: imp,
			File:   impFile,
		})
		if err != nil {
			return fmt.Errorf("import create: %w", err)
		}

		j, err = r.Jobs.Create(ctx, impJob.Job)
		if err != nil {
			// Unwapping error to make every error a 500 here
			return fmt.Errorf("job create: %s", err.Error())
		}
		return nil
	}, fmt.Sprintf("%s_%s", p.Kind.String(), p.UserID)); err != nil {
		var dup *apperr.DuplicateError
		if errors.As(err, &dup) {
			dupImp, e := s.repos.Imports.GetByUserAndFileSHA256(ctx, imp.UserID, imp.FileSHA256)
			if e != nil {
				return nil, fmt.Errorf("%s.%s: WithinTx: %w", logPrefix, importLogPrefix, err)
			}
			dup.Data = map[string]string{
				"importId": dupImp.ID.String(),
			}
			return nil, fmt.Errorf("%s.%s: WithinTx: %w", logPrefix, importLogPrefix, err)
		}
		return nil, fmt.Errorf("%s.%s: WithinTx: %w", logPrefix, importLogPrefix, err)
	}
	if i != nil && i.Import != nil && imp != nil {
		*imp = *(i.Import)
	}
	if i != nil && i.File != nil && impFile != nil {
		*impFile = *(i.File)
	}
	if j != nil && impJob.Job != nil {
		*(impJob.Job) = *j
	}

	return impJob, nil
}

func (s *AssetsHandler) GetImportStatus(ctx context.Context, p *domain.GetImportStatusParams) (*domain.ImportJob, error) {
	var job *domain.Job
	var imp *domain.ImportWithRowErrors
	var err error
	if err := s.transactor.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
		job, err = r.Jobs.GetByImportAndUser(ctx, &domain.IDAndUserID{
			UserID: p.UserID,
			ID:     p.ImportID,
		})
		if err != nil {
			return fmt.Errorf("%s.%s: get job: %w", logPrefix, getImportStatusLogPrefix, err)
		}

		imp, err = r.Imports.GetStatus(ctx, &domain.IDAndUserID{
			UserID: p.UserID,
			ID:     p.ImportID,
		})
		if err != nil {
			return fmt.Errorf("%s.%s: get import: %w", logPrefix, getImportStatusLogPrefix, err)
		}

		return nil
	}, fmt.Sprintf("%s_%s_%s", "get_import_status", p.UserID, p.ImportID)); err != nil {
		return nil, fmt.Errorf("%s.%s: WithinTx: %w", logPrefix, getImportStatusLogPrefix, err)
	}

	return &domain.ImportJob{
		Job:    job,
		Import: imp,
	}, nil
}
