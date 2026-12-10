package assetshandler

import (
	"coderchirag/folio-tracker/lib/domain"
	"context"
)

type Instrument interface {
	AssetType() []domain.AssetTypeCode
	ImportTxns(ctx context.Context, imp *domain.ImportWithFile) (domain.Planner, []*domain.ImportRowError, error)
}

type ImportRepo interface {
	Create(ctx context.Context, imp *domain.ImportWithFile) error
	GetStatus(ctx context.Context, p *domain.IDAndUserID) (*domain.ImportIDUserAndStatus, error)
	GetByIDAndUser(ctx context.Context, p *domain.IDAndUserID, f *domain.ImportStatusFilter) (*domain.Import, error)
	GetByUserAndFileSHA256(ctx context.Context, userID domain.ID, fileSHA256 []byte) (*domain.ImportIDUserAndStatus, error)
	GetWithFile(ctx context.Context, p *domain.IDAndUserID) (*domain.ImportWithFile, error)
	// Always marks processing to only queued / processing imports
	MarkProcessing(ctx context.Context, imp *domain.Import) error
	// Always completes only queued / processing imports
	Complete(ctx context.Context, imp *domain.Import) error
	// Always completes only queued / processing imports
	// Must be run inside a transaction
	CompleteWithErrors(ctx context.Context, imp *domain.ImportWithRowErrors) error
	// Always fails only queued / processing imports
	Fail(ctx context.Context, imp *domain.Import) error
}

type JobRepo interface {
	Create(ctx context.Context, job *domain.Job) error
	GetStatus(ctx context.Context, p *domain.IDAndUserID) (*domain.JobIDUserAndStatus, error)
	Complete(ctx context.Context, job *domain.Job) error
	Fail(ctx context.Context, j *domain.Job, cause string) error
	FailReaped(ctx context.Context, j *domain.Job, cause string) error
}

type TransactionRepo interface {
	domain.StockTradeWriter
}

type UserRepo interface {
	// Must be called inside transaction
	LockUser(ctx context.Context, id domain.ID) error
}

type Transactor interface {
	// WithinTx runs fn in one transaction: it commits if fn returns nil and rolls back otherwise.
	// fn may run more than once (retried on deadlock), so it must contain only database work.
	WithinTx(ctx context.Context, fn func(ctx context.Context, R *TxRepos) error, txName string) error
}
