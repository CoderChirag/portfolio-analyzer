package assetshandler

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"errors"
	"fmt"
)

const (
	handleLogPrefix     = "Handle"
	failLogPrefix       = "Fail"
	failReapedLogPrefix = "FailReaped"

	processImportLogPrefix            = "processImport"
	processImportWithinTxLogPrefix    = "processImport:WithinTx"
	processImportTxnsLogPrefix        = "processImportTxns"
	processImportTxsWithinTxLogPrefix = "processImportTxns:WithinTx"

	failImportLogPrefix         = "failImport"
	failImportWithinTxLogPrefix = "failImport:WithinTx"
)

func (s *AssetsHandler) Handle(ctx context.Context, job *domain.Job) error {
	switch job.Type {
	case domain.JobImportProcess:
		if err := s.processImport(ctx, job); err != nil {
			return getHandlerError(err, handleLogPrefix)
		}
		return nil
	default:
		var ve apperr.ValidationError
		ve.Add("jobType", fmt.Errorf("%w: %s", ErrJobTypeNotSupported, string(job.Type)))
		return getHandlerError(ve, handleLogPrefix)
	}
}

func (s *AssetsHandler) Fail(ctx context.Context, job *domain.Job, cause error) error {
	switch job.Type {
	case domain.JobImportProcess:
		if err := s.failImport(ctx, job, false, cause); err != nil {
			return fmt.Errorf("%s:%s: %w", logPrefix, failLogPrefix, err)
		}
	default:
		var ve apperr.ValidationError
		ve.Add("jobType", fmt.Errorf("%w: %s", ErrJobTypeNotSupported, string(job.Type)))
		return getHandlerError(ve, failLogPrefix)
	}
	return nil
}

func (s *AssetsHandler) FailReaped(ctx context.Context, job *domain.Job, cause error) error {
	switch job.Type {
	case domain.JobImportProcess:
		if err := s.failImport(ctx, job, true, cause); err != nil {
			return fmt.Errorf("%s:%s: %w", logPrefix, failReapedLogPrefix, err)
		}
	default:
		var ve apperr.ValidationError
		ve.Add("jobType", fmt.Errorf("%w: %s", ErrJobTypeNotSupported, string(job.Type)))
		return getHandlerError(ve, failReapedLogPrefix)
	}
	return nil
}

func (s *AssetsHandler) processImport(ctx context.Context, job *domain.Job) error {
	var ve apperr.ValidationError
	var payload domain.ImportJobPayload
	if err := job.Payload.Unmarshal(&payload); err != nil {
		ve.Add("payload", fmt.Errorf("%w: %w", ErrParseJobPayload, err))
		return fmt.Errorf("%s.%s: %w", logPrefix, processImportLogPrefix, ve)
	}

	imp, err := s.repos.Imports.GetWithFile(ctx,
		&domain.IDAndUserID{
			ID:     payload.ImportID,
			UserID: job.UserID,
		},
	)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			// The import is created in the same transaction as its job, so a missing one won't appear on retry.
			return fmt.Errorf("%s.%s: %w: %w: %w", logPrefix, processImportLogPrefix, apperr.ErrPermanent, ErrImportNotFound, err)
		}
		return fmt.Errorf("%s.%s: %w", logPrefix, processImportLogPrefix, err)
	} else if imp == nil || imp.Import == nil {
		ve.Add("import", ErrImportNotFound)
		return fmt.Errorf("%s.%s: %w", logPrefix, processImportLogPrefix, ve)
	} else if imp.File == nil {
		ve.Add("import file", ErrImportFileNotFound)
		return fmt.Errorf("%s.%s: %w", logPrefix, processImportLogPrefix, ve)
	}

	if imp.Status != domain.ImportQueued && imp.Status != domain.ImportProcessing {
		return fmt.Errorf("%s.%s: %w", logPrefix, processImportLogPrefix, domain.ErrLeaseLost)
	}

	var i *domain.Import
	if err := s.transactor.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
		i, err = r.Imports.MarkProcessing(ctx, imp.Import)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", logPrefix, processImportWithinTxLogPrefix, err)
		}
		return nil
	}, fmt.Sprintf("mark_job_processing_%s", job.ID.String())); err != nil {
		return err
	}
	if i != nil && imp != nil && imp.Import != nil {
		*(imp.Import) = *i
	}

	switch imp.Kind.ImportType() {
	case domain.ImportTypeTransactions:
		if err := s.processImportTxns(ctx, job, imp); err != nil {
			return fmt.Errorf("%s.%s: %w", logPrefix, processImportLogPrefix, err)
		}
	default:
		ve.Add("import kind", fmt.Errorf("%w: %s", ErrImportTypeNotSupported, string(imp.Kind.ImportType())))
		return fmt.Errorf("%s.%s: %w", logPrefix, processImportLogPrefix, ve)
	}
	return nil
}

// Only commits if job is a success, i.e, err is non-nil.
// Job success can still lead to import being Failed / completed_with_errors
// Err cases are handled by Fail handler.
func (s *AssetsHandler) processImportTxns(ctx context.Context, job *domain.Job, imp *domain.ImportWithFile) error {
	var ve apperr.ValidationError
	inst := s.getInstrument(imp.Kind.AssetType())
	if inst == nil {
		ve.Add("instrument", fmt.Errorf("%s.%s: %w: %s", logPrefix, processImportTxnsLogPrefix, ErrInstrumentNotSupported, string(imp.Kind.AssetType())))
		return ve
	}

	plan, rowErrs, err := inst.ImportTxns(ctx, imp)
	if err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, processImportTxnsLogPrefix, err)
	}

	var j *domain.Job
	var i *domain.Import
	var iR *domain.ImportWithRowErrors
	if err := s.transactor.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
		j, err = r.Jobs.Complete(ctx, job)
		if err != nil {
			return fmt.Errorf("%s.%s: complete job: %w", logPrefix, processImportTxsWithinTxLogPrefix, err)
		}

		if err := r.Users.LockUser(ctx, imp.UserID); err != nil {
			return fmt.Errorf("%s.%s: lock user: %w", logPrefix, processImportTxsWithinTxLogPrefix, err)
		}

		if plan != nil {
			if err := plan.Implement(ctx, &domain.PlanRepos{
				StockTrades: r.Transactions,
			}); err != nil {
				return fmt.Errorf("%s.%s: implement plan: %w", logPrefix, processImportTxsWithinTxLogPrefix, err)
			}
		}

		switch imp.Status {
		case domain.ImportSucceeded:
			i, err = r.Imports.Complete(ctx, imp.Import)
			if err != nil {
				return fmt.Errorf("%s.%s: complete import: %w", logPrefix, processImportTxsWithinTxLogPrefix, err)
			}
		case domain.ImportCompletedWithErrors:
			iR, err = r.Imports.CompleteWithErrors(ctx, &domain.ImportWithRowErrors{
				Import:    imp.Import,
				RowErrors: rowErrs,
			})
			if err != nil {
				return fmt.Errorf("%s.%s: complete import with errors: %w", logPrefix, processImportTxsWithinTxLogPrefix, err)
			}
		case domain.ImportFailed:
			i, err = r.Imports.Fail(ctx, imp.Import)
			if err != nil {
				return fmt.Errorf("%s.%s: fail import: %w", logPrefix, processImportTxsWithinTxLogPrefix, err)
			}
		default:
			ve.Add("import status", fmt.Errorf("%s.%s: invalid import status", logPrefix, processImportTxsWithinTxLogPrefix))
			return ve
		}

		return nil
	}, fmt.Sprintf("%s_%s", string(job.Type), job.ID.String())); err != nil {
		return err
	}
	if j != nil && job != nil {
		*job = *j
	}
	if i != nil && imp != nil && imp.Import != nil {
		*(imp.Import) = *i
	}
	if iR != nil && iR.Import != nil && imp != nil && imp.Import != nil {
		*(imp.Import) = *(iR.Import)
	}

	return nil
}

func (s *AssetsHandler) failImport(ctx context.Context, job *domain.Job, reaped bool, cause error) error {
	var jobFailFunc func(r *TxRepos) func(ctx context.Context, j *domain.Job, cause string) (*domain.Job, error)
	var jobFailFuncLog string
	if reaped {
		jobFailFunc = func(r *TxRepos) func(ctx context.Context, j *domain.Job, cause string) (*domain.Job, error) {
			return r.Jobs.FailReaped
		}
		jobFailFuncLog = "jobs.FailReaped"
	} else {
		jobFailFunc = func(r *TxRepos) func(ctx context.Context, j *domain.Job, cause string) (*domain.Job, error) {
			return r.Jobs.Fail
		}
		jobFailFuncLog = "jobs.Fail"
	}

	var payload domain.ImportJobPayload
	if err := job.Payload.Unmarshal(&payload); err != nil {
		failureCause := fmt.Sprintf("%s.%s: payload unmarshal failed: %s; job fail cause: %s", logPrefix, failImportLogPrefix, err.Error(), cause.Error())
		var j *domain.Job
		if err := s.transactor.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
			var e error
			j, e = jobFailFunc(r)(ctx, job, failureCause)
			if e != nil {
				return fmt.Errorf("%s.%s: %s: %w; failureCause: %s", logPrefix, failImportLogPrefix, jobFailFuncLog, e, failureCause)
			}
			return nil
		}, fmt.Sprintf("fail_job_%s", job.ID.String())); err != nil {
			return err
		}
		if j != nil && job != nil {
			*job = *j
		}

		return nil
	}

	imp, err := s.repos.Imports.GetByIDAndUser(ctx,
		&domain.IDAndUserID{
			ID:     payload.ImportID,
			UserID: job.UserID,
		},
		&domain.ImportStatusFilter{
			Statuses: []domain.ImportStatus{
				domain.ImportQueued,
				domain.ImportProcessing,
			},
		},
	)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			failureCause := fmt.Sprintf("%s.%s: %s: %s; job fail cause: %s", logPrefix, failImportLogPrefix, ErrImportNotFound.Error(), err.Error(), cause.Error())
			var j *domain.Job
			if err := s.transactor.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
				var e error
				j, e = jobFailFunc(r)(ctx, job, failureCause)
				if e != nil {
					return fmt.Errorf("%s.%s: %s: %w; failureCause: %s", logPrefix, failImportLogPrefix, jobFailFuncLog, e, failureCause)
				}
				return nil
			}, fmt.Sprintf("fail_job_%s", job.ID.String())); err != nil {
				return err
			}
			if j != nil && job != nil {
				*job = *j
			}

			return nil
		}
		return fmt.Errorf("%s.%s: %w: %w", logPrefix, failImportLogPrefix, ErrImportNotFound, err)
	}

	imp.ErrorCode = ERR_INTERNAL
	imp.ErrorMsg = ErrInternal.Error()

	var j *domain.Job
	var i *domain.Import
	if err := s.transactor.WithinTx(ctx, func(ctx context.Context, r *TxRepos) error {
		if reaped {
			j, err = r.Jobs.FailReaped(ctx, job, cause.Error())
			if err != nil {
				return fmt.Errorf("%s.%s: fail reaped job: %w", logPrefix, failImportWithinTxLogPrefix, err)
			}
		} else {
			j, err = r.Jobs.Fail(ctx, job, cause.Error())
			if err != nil {
				return fmt.Errorf("%s.%s: fail job: %w", logPrefix, failImportWithinTxLogPrefix, err)
			}
		}

		i, err = r.Imports.Fail(ctx, imp)
		if err != nil {
			return fmt.Errorf("%s.%s: fail import: %w", logPrefix, failImportWithinTxLogPrefix, err)
		}

		return nil
	}, fmt.Sprintf("fail_%s_%s", string(job.Type), job.ID.String())); err != nil {
		return err
	}
	if j != nil && job != nil {
		*job = *j
	}
	if i != nil && imp != nil {
		*imp = *i
	}

	return nil
}
