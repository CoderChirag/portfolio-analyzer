package usersrepo

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/db"
	"coderchirag/folio-tracker/lib/db/repository"
	"coderchirag/folio-tracker/lib/db/repository/internal/dberr"
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/model"
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/table"
	"coderchirag/folio-tracker/lib/domain"
	"context"
	"fmt"

	mysqldialect "github.com/go-jet/jet/v2/mysql"
)

const (
	logPrefix           = "repo:User"
	createLogPrefix     = "Create"
	getByIDLogPrefix    = "GetByID"
	getByEmailLogPrefix = "GetByEmail"
	updateLogPrefix     = "Update"
	lockUserLogPrefix   = "LockUser"
)

var userUniqueKeys = map[string]dberr.UniqueKeyField{
	"uq_users_email": {Field: "email", Reason: domain.ErrUserEmailTaken},
	"uq_users_pan":   {Field: "pan", Reason: domain.ErrUserPANTaken},
}

type User struct {
	db db.DBTX
}

func New(db db.DBTX) *User {
	return &User{
		db: db,
	}
}

// WithTx returns a copy of the repo that runs its queries in tx.
func (r *User) WithTx(tx db.DBTX) *User {
	return &User{
		db: tx,
	}
}

// Should be called inside a txn
func (r *User) Create(ctx context.Context, u *domain.User) (*domain.User, error) {
	if err := u.Validate(); err != nil {
		return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, createLogPrefix, err)
	}

	row := toUserModel(u)
	q := table.Users.INSERT(
		table.Users.AllColumns.Except(
			table.Users.Version,
			table.Users.CreatedAt,
			table.Users.UpdatedAt,
		),
	).MODEL(row)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert", logPrefix, createLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return nil, fmt.Errorf("%s.%s: insert: %w", logPrefix, createLogPrefix, dberr.MapWriteError(err, userUniqueKeys))
	}

	q2 := table.Users.SELECT(
		table.Users.AllColumns,
	).FROM(table.Users).WHERE(
		table.Users.ID.EQ(mysqldialect.Blob(row.ID.Binary())),
	)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, createLogPrefix), q2)

	var reloaded model.Users
	if err := q2.QueryContext(ctx, r.db, &reloaded); err != nil {
		return nil, fmt.Errorf("%s.%s: reload: %w", logPrefix, createLogPrefix, dberr.MapError(err))
	}

	return toUserDomain(&reloaded), nil
}

func (r *User) GetByID(ctx context.Context, userID domain.ID) (*domain.User, error) {
	if userID.IsZero() {
		var ve apperr.ValidationError
		ve.Add("userId", domain.ErrUserIDRequired)
		return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, getByIDLogPrefix, ve)
	}

	q := table.Users.
		SELECT(table.Users.AllColumns).
		FROM(table.Users).
		WHERE(table.Users.ID.EQ(mysqldialect.Blob(userID.Binary())))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:query", logPrefix, getByIDLogPrefix), q)

	var out model.Users
	err := q.QueryContext(ctx, r.db, &out)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: query: %w", logPrefix, getByIDLogPrefix, dberr.MapError(err))
	}

	return toUserDomain(&out), nil
}

func (r *User) GetByEmail(ctx context.Context, userEmail string) (*domain.User, error) {
	if err := domain.ValidateEmail(userEmail); err != nil {
		var ve apperr.ValidationError
		ve.Add("userEmail", err)
		return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, getByEmailLogPrefix, ve)
	}

	q := table.Users.
		SELECT(table.Users.AllColumns).
		FROM(table.Users).
		WHERE(table.Users.Email.EQ(mysqldialect.String(domain.NormalizeEmail(userEmail))))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:query", logPrefix, getByEmailLogPrefix), q)

	var out model.Users
	err := q.QueryContext(ctx, r.db, &out)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: query: %w", logPrefix, getByEmailLogPrefix, dberr.MapError(err))
	}

	return toUserDomain(&out), nil
}

// Update saves name, email and PAN if nobody changed the row since u was read.
// It returns ErrConflict if the version moved on, ErrNotFound if the row is gone.
// Should be called inside a txn
func (r *User) Update(ctx context.Context, u *domain.User) (*domain.User, error) {
	if err := u.Validate(); err != nil {
		return nil, fmt.Errorf("%s.%s: validate: %w", logPrefix, updateLogPrefix, err)
	}

	row := toUserModel(u)
	row.Version = u.Version + 1
	q := table.Users.
		UPDATE(
			table.Users.AllColumns.Except(
				table.Users.UpdatedAt,
				table.Users.CreatedAt,
			)).
		MODEL(row).
		WHERE(mysqldialect.AND(
			table.Users.ID.EQ(mysqldialect.Blob(row.ID.Binary())),
			table.Users.Version.EQ(mysqldialect.Uint32(u.Version)),
		))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:update", logPrefix, updateLogPrefix), q)

	res, err := q.ExecContext(ctx, r.db)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: update: %w", logPrefix, updateLogPrefix, dberr.MapWriteError(err, userUniqueKeys))
	}

	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("%s.%s: update:rows_affected: %w", logPrefix, updateLogPrefix, dberr.MapError(err))
	}

	var cur model.Users
	q2 := table.Users.
		SELECT(table.Users.AllColumns).
		FROM(table.Users).
		WHERE(table.Users.ID.EQ(mysqldialect.Blob(row.ID.Binary())))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, updateLogPrefix), q2)

	if err := q2.QueryContext(ctx, r.db, &cur); err != nil {
		return nil, fmt.Errorf("%s.%s: reload: %w", logPrefix, updateLogPrefix, dberr.MapError(err)) // ErrNotFound if gone
	}

	if n == 0 {
		// Version moved on.
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, updateLogPrefix, apperr.ErrConflict)
	}

	return toUserDomain(&cur), nil
}

// Must be called inside transaction
func (r *User) LockUser(ctx context.Context, id domain.ID) error {
	if id.IsZero() {
		var ve apperr.ValidationError
		ve.Add("id", domain.ErrUserIDRequired)
		return fmt.Errorf("%s.%s: validate: %w", logPrefix, lockUserLogPrefix, ve)
	}

	q := table.Users.
		SELECT(table.Users.ID).
		FROM(table.Users).
		WHERE(table.Users.ID.EQ(mysqldialect.Blob(id.Binary()))).
		FOR(mysqldialect.UPDATE())
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:query", logPrefix, lockUserLogPrefix), q)

	var locked model.Users
	if err := q.QueryContext(ctx, r.db, &locked); err != nil {
		return fmt.Errorf("%s.%s: query: %w", logPrefix, lockUserLogPrefix, dberr.MapError(err))
	}

	return nil
}
