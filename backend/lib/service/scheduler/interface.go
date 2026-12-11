package scheduler

import (
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"time"
)

type Handler interface {
	Handle(ctx context.Context, job *domain.Job) error
	Fail(ctx context.Context, job *domain.Job, cause error) error
	FailReaped(ctx context.Context, job *domain.Job, cause error) error
}

type JobRepo interface {
	// Claim locks and leases up to p.Limit due jobs of p.Type.
	// It must run inside a transaction, or the FOR UPDATE locks are released immediately.
	Claim(ctx context.Context, p *domain.JobClaim) ([]*domain.Job, error)
	// Should be called inside txn.
	Release(ctx context.Context, j *domain.Job) (*domain.Job, error)
	// Should be called inside txn.
	ReQueue(ctx context.Context, j *domain.Job, delay time.Duration, cause string) (*domain.Job, error)
	// ReapExpired locks expired jobs to requeue/fail them
	// It must run inside a transaction, or the FOR UPDATE locks are released immediately.
	ReapExpired(ctx context.Context, types []domain.JobType, limit int) (requeued []*domain.Job, failed []*domain.Job, err error)
}

type Transactor interface {
	// WithinTx runs fn in one transaction: it commits if fn returns nil and rolls back otherwise.
	// fn may run more than once (retried on deadlock), so it must contain only database work.
	WithinTx(ctx context.Context, fn func(ctx context.Context, r *TxRepos) error, txName string) error
}
