package usersrepo

import (
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/model"
	"coderchirag/folio-tracker/lib/domain"
)

func toUserModel(d *domain.User) *model.Users {
	if d == nil {
		return nil
	}

	u := &model.Users{
		ID:        d.ID,
		Name:      d.Name,
		Email:     d.Email,
		CreatedAt: d.CreatedAt,
		UpdatedAt: d.UpdatedAt,
		Version:   d.Version,
	}

	if d.PAN != "" {
		u.Pan = &d.PAN
	}

	return u
}

func toUserDomain(m *model.Users) *domain.User {
	if m == nil {
		return nil
	}

	u := &domain.User{
		ID:        m.ID,
		Name:      m.Name,
		Email:     m.Email,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
		Version:   m.Version,
	}

	if m.Pan != nil {
		u.PAN = *m.Pan
	}

	return u
}
