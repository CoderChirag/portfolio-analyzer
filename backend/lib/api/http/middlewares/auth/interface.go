package httpauthmiddleware

import (
	"coderchirag/folio-tracker/lib/domain"
	"context"
)

type Account interface {
	GetUserByID(ctx context.Context, id string) (*domain.User, error)
}
