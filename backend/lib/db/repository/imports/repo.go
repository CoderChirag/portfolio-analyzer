package importsrepo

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
	logPrefix                       = "repo:Import"
	createLogPrefix                 = "Create"
	getStatusLogPrefix              = "GetStatus"
	getByIDAndUserLogPrefix         = "GetByIDAndUser"
	getByUserAndFileSHA256LogPrefix = "GetByUserAndFileSHA256"
	getWithFileLogPrefix            = "GetWithFile"
	markProcessingLogPrefix         = "MarkProcessing"
	completeLogPrefix               = "Complete"
	completeWithErrorsLogPrefix     = "CompleteWithErrors"
	failLogPrefix                   = "Fail"

	execFencedLogPrefix   = "execFenced"
	execContextLogPrefix  = "ExecContext"
	queryContextLogPrefix = "QueryContext"
)

var importUniqueKeys = map[string]dberr.UniqueKeyField{
	"uq_imports_user_file": {Field: "file", Reason: domain.ErrDuplicateFile},
}

var importFileUniqueKeys = map[string]dberr.UniqueKeyField{}

var importRowErrorsUniqueKeys = map[string]dberr.UniqueKeyField{}

type Import struct {
	db  db.DBTX
	now db.Clock
}

func New(db db.DBTX, now db.Clock) *Import {
	return &Import{
		db:  db,
		now: now,
	}
}

func (r *Import) WithTx(tx db.DBTX) *Import {
	return &Import{
		db:  tx,
		now: r.now,
	}
}

func (r *Import) Create(ctx context.Context, imp *domain.ImportWithFile) error {
	if err := imp.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, createLogPrefix, err)
	}

	now := r.now()
	impRow := toImportModel(imp.Import)
	fileRow := toImportFileModel(imp.File)
	impRow.CreatedAt, impRow.UpdatedAt = now, now
	fileRow.CreatedAt = now

	q := table.Imports.INSERT(table.Imports.AllColumns).MODEL(impRow)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert_import", logPrefix, createLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return fmt.Errorf("%s.%s: insert import: %w", logPrefix, createLogPrefix, dberr.MapWriteError(err, importUniqueKeys))
	}

	q = table.ImportFiles.INSERT(table.ImportFiles.AllColumns).MODEL(fileRow)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert_file", logPrefix, createLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return fmt.Errorf("%s.%s: %s: %w", logPrefix, createLogPrefix, execContextLogPrefix, dberr.MapWriteError(err, importFileUniqueKeys))
	}

	imp.Import.CreatedAt, imp.Import.UpdatedAt = now, now
	imp.File.CreatedAt = now
	return nil
}

func (r *Import) GetStatus(ctx context.Context, p *domain.IDAndUserID) (*domain.ImportWithRowErrors, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getStatusLogPrefix, err)
	}

	q := table.Imports.
		SELECT(
			table.Imports.AllColumns,
			table.ImportRowErrors.AllColumns,
		).
		FROM(table.Imports.LEFT_JOIN(
			table.ImportRowErrors,
			table.Imports.ID.EQ(table.ImportRowErrors.ImportID),
		)).
		WHERE(mysqldialect.AND(
			table.Imports.ID.EQ(mysqldialect.Blob(p.ID.Binary())),
			table.Imports.UserID.EQ(mysqldialect.Blob(p.UserID.Binary())),
		))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, getStatusLogPrefix), q)

	var row struct {
		*model.Imports
		RowErrors []*model.ImportRowErrors
	}
	err := q.QueryContext(ctx, r.db, &row)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: %s: %w", logPrefix, getStatusLogPrefix, queryContextLogPrefix, dberr.MapError(err))
	}

	out := &domain.ImportWithRowErrors{
		Import:    toImportDomain(row.Imports),
		RowErrors: make([]*domain.ImportRowError, len(row.RowErrors)),
	}

	for i, re := range row.RowErrors {
		out.RowErrors[i] = toImportRowErrorsDomain(re)
	}

	return out, nil
}

func (r *Import) GetByIDAndUser(ctx context.Context, p *domain.IDAndUserID, f *domain.ImportStatusFilter) (*domain.Import, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getByIDAndUserLogPrefix, err)
	}

	cond := mysqldialect.AND(
		table.Imports.ID.EQ(mysqldialect.Blob(p.ID.Binary())),
		table.Imports.UserID.EQ(mysqldialect.Blob(p.UserID.Binary())),
	)

	if f != nil && len(f.Statuses) > 0 {
		statusFilters := make([]mysqldialect.Expression, len(f.Statuses))
		for i, s := range f.Statuses {
			statusFilters[i] = mysqldialect.String(string(s))
		}
		cond = cond.AND(table.Imports.Status.IN(statusFilters...))
	}

	q := table.Imports.
		SELECT(table.Imports.AllColumns).
		FROM(table.Imports).
		WHERE(cond)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, getByIDAndUserLogPrefix), q)

	var row model.Imports
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getByIDAndUserLogPrefix, dberr.MapError(err))
	}

	return toImportDomain(&row), nil
}

func (r *Import) GetByUserAndFileSHA256(ctx context.Context, userID domain.ID, fileSHA256 []byte) (*domain.Import, error) {
	if userID.IsZero() {
		var errs apperr.ValidationError
		errs.Add("userId", domain.ErrUserIDRequired)
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getByUserAndFileSHA256LogPrefix, errs.Err())
	}

	q := table.Imports.SELECT(
		table.Imports.AllColumns,
	).FROM(table.Imports).WHERE(mysqldialect.AND(
		table.Imports.UserID.EQ(mysqldialect.Blob(userID.Binary())),
		table.Imports.FileSha256.EQ(mysqldialect.Blob(fileSHA256)),
	)).
		ORDER_BY(table.Imports.ID)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, getByUserAndFileSHA256LogPrefix), q)

	var row model.Imports
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getByUserAndFileSHA256LogPrefix, dberr.MapError(err))
	}

	return toImportDomain(&row), nil
}

func (r *Import) GetWithFile(ctx context.Context, p *domain.IDAndUserID) (*domain.ImportWithFile, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getWithFileLogPrefix, err)
	}

	q := mysqldialect.SELECT(
		table.Imports.AllColumns,
		table.ImportFiles.AllColumns,
	).FROM(
		table.Imports.LEFT_JOIN(
			table.ImportFiles,
			table.Imports.ID.EQ(table.ImportFiles.ImportID),
		),
	).WHERE(mysqldialect.AND(
		table.Imports.ID.EQ(mysqldialect.Blob(p.ID.Binary())),
		table.Imports.UserID.EQ(mysqldialect.Blob(p.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, getWithFileLogPrefix), q)

	var row struct {
		*model.Imports
		File *model.ImportFiles
	}
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getWithFileLogPrefix, dberr.MapError(err))
	}

	out := &domain.ImportWithFile{}
	if row.Imports != nil {
		out.Import = toImportDomain(row.Imports)
	}
	if row.File != nil {
		out.File = toImportFileDomain(row.File)
	}

	return out, nil
}

func (r *Import) execFenced(ctx context.Context, log string, q mysqldialect.UpdateStatement) error {
	repository.LogQuery(ctx, fmt.Sprintf("%s: %s", log, execFencedLogPrefix), q)

	res, err := q.ExecContext(ctx, r.db)
	if err != nil {
		return fmt.Errorf("%s: %s: %w", log, execFencedLogPrefix, dberr.MapWriteError(err, importUniqueKeys))
	}

	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("%s: %s: RowsAffected: %w", log, execFencedLogPrefix, dberr.MapWriteError(err, importUniqueKeys))
	} else if n == 0 {
		return fmt.Errorf("%s: %s: %w", log, execFencedLogPrefix, domain.ErrLeaseLost)
	}

	return nil
}

func (r *Import) ownedBy(p *domain.IDAndUserID) mysqldialect.BoolExpression {
	return mysqldialect.AND(
		table.Imports.ID.EQ(mysqldialect.Blob(p.ID.Binary())),
		table.Imports.UserID.EQ(mysqldialect.Blob(p.UserID.Binary())),
		table.Imports.Status.IN(
			mysqldialect.String(string(domain.ImportQueued)),
			mysqldialect.String(string(domain.ImportProcessing)),
		),
	)
}

// Always marks processing to only queued / processing imports
func (r *Import) MarkProcessing(ctx context.Context, imp *domain.Import) error {
	p := &domain.IDAndUserID{
		ID:     imp.ID,
		UserID: imp.UserID,
	}
	if err := p.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, markProcessingLogPrefix, err)
	}

	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s:update", logPrefix, markProcessingLogPrefix),
		table.Imports.UPDATE().SET(
			table.Imports.Status.SET(mysqldialect.String(string(domain.ImportProcessing))),
			table.Imports.StartedAt.SET(mysqldialect.TimestampExp(
				mysqldialect.COALESCE(table.Imports.StartedAt, mysqldialect.NOW(3)),
			)),
			table.Imports.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
		).WHERE(r.ownedBy(p)),
	); err != nil {
		return err
	}

	q := table.Imports.SELECT(
		table.Imports.AllColumns,
	).FROM(table.Imports).WHERE(r.ownedBy(p))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, markProcessingLogPrefix), q)

	var row model.Imports
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, markProcessingLogPrefix, err)
	}

	imp.Status, imp.UpdatedAt = row.Status, row.UpdatedAt
	if row.StartedAt != nil {
		imp.StartedAt = *row.StartedAt
	}

	return nil
}

// Always completes only queued / processing imports
func (r *Import) Complete(ctx context.Context, imp *domain.Import) error {
	if err := imp.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, completeLogPrefix, err)
	}

	if imp.RowsTotal == nil {
		var errs apperr.ValidationError
		errs.Add("rowsTotal", ErrRowsTotalRequired)
		return fmt.Errorf("%s.%s: %w", logPrefix, completeLogPrefix, errs.Err())
	}

	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s:update", logPrefix, completeLogPrefix),
		table.Imports.UPDATE().SET(
			table.Imports.Status.SET(mysqldialect.String(string(domain.ImportSucceeded))),
			table.Imports.RowsTotal.SET(mysqldialect.Int(int64(*imp.RowsTotal))),
			table.Imports.RowsProcessed.SET(mysqldialect.Int(int64(imp.RowsProcessed))),
			table.Imports.RowsImported.SET(mysqldialect.Int(int64(imp.RowsImported))),
			table.Imports.RowsDuplicate.SET(mysqldialect.Int(int64(imp.RowsDuplicate))),
			table.Imports.FinishedAt.SET(mysqldialect.NOW(3)),
			table.Imports.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
		).WHERE(r.ownedBy(&domain.IDAndUserID{
			ID:     imp.ID,
			UserID: imp.UserID,
		})),
	); err != nil {
		return err
	}

	q := table.Imports.SELECT(
		table.Imports.AllColumns,
	).FROM(table.Imports).WHERE(mysqldialect.AND(
		table.Imports.ID.EQ(mysqldialect.Blob(imp.ID.Binary())),
		table.Imports.UserID.EQ(mysqldialect.Blob(imp.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, completeLogPrefix), q)

	var row model.Imports
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, completeLogPrefix, err)
	}

	imp.Status, imp.UpdatedAt = row.Status, row.UpdatedAt
	if row.FinishedAt != nil {
		imp.FinishedAt = *row.FinishedAt
	}

	return nil
}

// Always completes only queued / processing imports
// Must be run inside a transaction
func (r *Import) CompleteWithErrors(ctx context.Context, imp *domain.ImportWithRowErrors) error {
	if err := imp.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, completeWithErrorsLogPrefix, err)
	}

	var errs apperr.ValidationError
	if imp.ErrorCode == "" {
		errs.Add("errorCode", ErrCodeMissing)
	}
	if imp.ErrorMsg == "" {
		errs.Add("errorMsg", ErrMsgMissing)
	}
	if len(imp.RowErrors) == 0 {
		errs.Add("rowErrors", ErrRowErrorsRequired)
	}
	if errs.Err() != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, completeWithErrorsLogPrefix, errs.Err())
	}

	sets := []any{
		table.Imports.Status.SET(mysqldialect.String(string(domain.ImportCompletedWithErrors))),
		table.Imports.RowsProcessed.SET(mysqldialect.Int(int64(imp.RowsProcessed))),
		table.Imports.RowsImported.SET(mysqldialect.Int(int64(imp.RowsImported))),
		table.Imports.RowsDuplicate.SET(mysqldialect.Int(int64(imp.RowsDuplicate))),
		table.Imports.RowsFailed.SET(mysqldialect.Int(int64(imp.RowsFailed))),
		table.Imports.ErrorCode.SET(mysqldialect.String(imp.ErrorCode)),
		table.Imports.ErrorMsg.SET(mysqldialect.String(imp.ErrorMsg)),
		table.Imports.FinishedAt.SET(mysqldialect.NOW(3)),
		table.Imports.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
	}

	if imp.RowsTotal != nil {
		sets = append(sets, table.Imports.RowsTotal.SET(mysqldialect.Int(int64(*imp.RowsTotal))))
	}

	updateQuery := table.Imports.UPDATE().SET(sets[0], sets[1:]...).WHERE(
		r.ownedBy(&domain.IDAndUserID{
			ID:     imp.ID,
			UserID: imp.UserID,
		}),
	)

	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s", logPrefix, completeWithErrorsLogPrefix),
		updateQuery,
	); err != nil {
		return err
	}

	rowsLen := min(len(imp.RowErrors), domain.MaxImportRowErrors)
	rows := make([]*model.ImportRowErrors, rowsLen)
	for i, re := range imp.RowErrors {
		if i == domain.MaxImportRowErrors {
			break
		}
		rows[i] = toImportRowErrorsModel(re)
		rows[i].CreatedAt = r.now()
	}

	q := table.ImportRowErrors.
		INSERT(table.ImportRowErrors.AllColumns).MODELS(rows)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, completeWithErrorsLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return fmt.Errorf("%s.%s: insert import row errors: %w", logPrefix, completeWithErrorsLogPrefix, dberr.MapWriteError(err, importRowErrorsUniqueKeys))
	}

	q2 := table.Imports.SELECT(
		table.Imports.AllColumns,
	).FROM(table.Imports).WHERE(mysqldialect.AND(
		table.Imports.ID.EQ(mysqldialect.Blob(imp.ID.Binary())),
		table.Imports.UserID.EQ(mysqldialect.Blob(imp.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, completeWithErrorsLogPrefix), q2)

	var row model.Imports
	if err := q2.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, completeWithErrorsLogPrefix, err)
	}

	imp.Status, imp.UpdatedAt = row.Status, row.UpdatedAt
	if row.FinishedAt != nil {
		imp.FinishedAt = *row.FinishedAt
	}

	return nil
}

// Always fails only queued / processing imports
func (r *Import) Fail(ctx context.Context, imp *domain.Import) error {
	if err := imp.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, failLogPrefix, err)
	}

	var errs apperr.ValidationError
	if imp.ErrorCode == "" {
		errs.Add("errorCode", ErrCodeMissing)
	}
	if imp.ErrorMsg == "" {
		errs.Add("errorMsg", ErrMsgMissing)
	}
	if errs.Err() != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, failLogPrefix, errs.Err())
	}

	sets := []any{
		table.Imports.Status.SET(mysqldialect.String(string(domain.ImportFailed))),
		table.Imports.RowsProcessed.SET(mysqldialect.Int(int64(imp.RowsProcessed))),
		table.Imports.RowsImported.SET(mysqldialect.Int(int64(imp.RowsImported))),
		table.Imports.RowsDuplicate.SET(mysqldialect.Int(int64(imp.RowsDuplicate))),
		table.Imports.RowsFailed.SET(mysqldialect.Int(int64(imp.RowsFailed))),
		table.Imports.ErrorCode.SET(mysqldialect.String(imp.ErrorCode)),
		table.Imports.ErrorMsg.SET(mysqldialect.String(imp.ErrorMsg)),
		table.Imports.FinishedAt.SET(mysqldialect.NOW(3)),
		table.Imports.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
	}

	if imp.RowsTotal != nil {
		sets = append(sets, table.Imports.RowsTotal.SET(mysqldialect.Int(int64(*imp.RowsTotal))))
	}

	updateQuery := table.Imports.UPDATE().SET(sets[0], sets[1:]...).WHERE(
		r.ownedBy(&domain.IDAndUserID{
			ID:     imp.ID,
			UserID: imp.UserID,
		}),
	)

	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s", logPrefix, failLogPrefix),
		updateQuery,
	); err != nil {
		return err
	}

	q := table.Imports.SELECT(
		table.Imports.AllColumns,
	).FROM(table.Imports).WHERE(mysqldialect.AND(
		table.Imports.ID.EQ(mysqldialect.Blob(imp.ID.Binary())),
		table.Imports.UserID.EQ(mysqldialect.Blob(imp.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, failLogPrefix), q)

	var row model.Imports
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, failLogPrefix, err)
	}

	imp.Status, imp.UpdatedAt = row.Status, row.UpdatedAt
	if row.FinishedAt != nil {
		imp.FinishedAt = *row.FinishedAt
	}

	return nil
}
