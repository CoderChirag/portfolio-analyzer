package accounts

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"fmt"
)

const (
	logPrefix               = "service:Accounts"
	signUpLogPrefix         = "Signup"
	signUpWithinTxLogPrefix = "Signup:WithinTx"
	getUserByIDLogPrefix    = "GetUserByID"
	getUserByEmailLogPrefix = "GetUserByEmail"
)

type Accounts struct {
	repos *Repos
	tx    Transactor
}

func New(repos *Repos, tx Transactor) *Accounts {
	return &Accounts{
		repos: repos,
		tx:    tx,
	}
}

func (s *Accounts) SignUp(ctx context.Context, in *domain.UserParams) (*domain.User, error) {
	u, err := domain.NewUser(in)
	if err != nil {
		return nil, err
	}

	var user *domain.User
	if err := s.tx.WithinTx(ctx, func(ctx context.Context, r *Repos) error {
		var err error
		if user, err = r.Users.Create(ctx, u); err != nil {
			return fmt.Errorf("%s.%s: %w", logPrefix, signUpWithinTxLogPrefix, err)
		}
		return nil
	}, fmt.Sprintf("signup_%s", u.ID.String())); err != nil {
		return nil, err
	}

	return user, nil
}

func (s *Accounts) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	userID, err := domain.ParseID(id)
	if err != nil {
		var errs apperr.ValidationError
		errs.Add("id", ErrInvalidUserID)
		return nil, errs
	}

	u, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getUserByIDLogPrefix, err)
	}

	return u, nil
}

func (s *Accounts) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	if err := domain.ValidateEmail(email); err != nil {
		var errs apperr.ValidationError
		errs.Add("email", err)
		return nil, errs
	}

	u, err := s.repos.Users.GetByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getUserByEmailLogPrefix, err)
	}

	return u, nil
}
