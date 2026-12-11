package accounts

import (
	"coderchirag/folio-tracker/lib/domain"
	"context"
)

type Transactor interface {
	// WithinTx runs fn in one transaction: it commits if fn returns nil and rolls back otherwise.
	// fn may run more than once (retried on deadlock), so it must contain only database work.
	WithinTx(ctx context.Context, fn func(ctx context.Context, r *Repos) error, txName string) error
}

type UserStore interface {
	// Should be called inside a txn
	Create(ctx context.Context, u *domain.User) (*domain.User, error)
	GetByID(ctx context.Context, userID domain.ID) (*domain.User, error)
	GetByEmail(ctx context.Context, userEmail string) (*domain.User, error)
	// Update saves name, email and PAN if nobody changed the row since u was read.
	// It returns ErrConflict if the version moved on, ErrNotFound if the row is gone.
	// Should be called inside a txn
	Update(ctx context.Context, u *domain.User) (*domain.User, error)
}
