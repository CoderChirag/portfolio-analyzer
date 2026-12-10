package jobsrepo

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/db"
	"coderchirag/folio-tracker/lib/db/repository"
	"coderchirag/folio-tracker/lib/db/repository/internal/dberr"
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/model"
	"coderchirag/folio-tracker/lib/db/repository/internal/jetgen/table"
	"coderchirag/folio-tracker/lib/domain"
	"coderchirag/folio-tracker/lib/utils"
	"context"
	"fmt"
	"time"

	mysqldialect "github.com/go-jet/jet/v2/mysql"
)

const (
	logPrefix            = "repo:Job"
	createLogPrefix      = "Create"
	getStatusLogPrefix   = "GetStatus"
	claimLogPrefix       = "Claim"
	execFencedLogPrefix  = "execFenced"
	completeLogPrefix    = "Complete"
	releaseLogPrefix     = "Release"
	requeueLogPrefix     = "ReQueue"
	failLogPrefix        = "Fail"
	failReapedLogPrefix  = "FailReaped"
	reapExpiredLogPrefix = "ReapExpired"

	execContextLogPrefix  = "ExecContext"
	queryContextLogPrefix = "QueryContext"

	maxLastErrorLen = 2048 // matches last_error VARCHAR(2048)
)

// TODO: Do a better handling of dedupe_key duplication error
var jobUniqueKeys = map[string]dberr.UniqueKeyField{
	"uq_jobs_dedupe_key": {Field: "dedupe_key", Reason: domain.ErrDuplicateJob},
}

type Job struct {
	db  db.DBTX
	now db.Clock
}

func New(db db.DBTX, now db.Clock) *Job {
	return &Job{
		db:  db,
		now: now,
	}
}

func (r *Job) WithTx(tx db.DBTX) *Job {
	return &Job{
		db:  tx,
		now: r.now,
	}
}

func (r *Job) Create(ctx context.Context, job *domain.Job) error {
	if err := job.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, createLogPrefix, err)
	}

	now := r.now()
	row := toJobModel(job)
	row.CreatedAt, row.UpdatedAt = now, now

	q := table.Jobs.INSERT(
		table.Jobs.ID,
		table.Jobs.JobType,
		table.Jobs.Payload,
		table.Jobs.DedupeKey,
		table.Jobs.UserID,
		table.Jobs.Status,
		table.Jobs.Attempts,
		table.Jobs.MaxAttempts,
		table.Jobs.AvailableAt,
		table.Jobs.LockedBy,
		table.Jobs.ClaimSeq,
		table.Jobs.LastError,
		table.Jobs.FinishedAt,
		table.Jobs.CreatedAt,
		table.Jobs.UpdatedAt,
	).VALUES(
		row.ID,
		row.JobType,
		row.Payload,
		row.DedupeKey,
		row.UserID,
		row.Status,
		row.Attempts,
		row.MaxAttempts,
		mysqldialect.NOW(3),
		row.LockedBy,
		row.ClaimSeq,
		row.LastError,
		row.FinishedAt,
		row.CreatedAt,
		row.UpdatedAt,
	)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:insert", logPrefix, createLogPrefix), q)

	if _, err := q.ExecContext(ctx, r.db); err != nil {
		return fmt.Errorf("%s.%s: insert: %w", logPrefix, createLogPrefix, dberr.MapWriteError(err, jobUniqueKeys))
	}

	q2 := table.Jobs.SELECT(
		table.Jobs.AllColumns,
	).FROM(table.Jobs).WHERE(
		table.Jobs.ID.EQ(mysqldialect.Blob(row.ID.Binary())),
	)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, createLogPrefix), q)

	var updated model.Jobs
	if err := q2.QueryContext(ctx, r.db, &updated); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, createLogPrefix, dberr.MapError(err))
	}

	job.AvailableAt = updated.AvailableAt
	job.CreatedAt, job.UpdatedAt = updated.CreatedAt, updated.UpdatedAt
	return nil
}

func (r *Job) GetStatus(ctx context.Context, p *domain.IDAndUserID) (*domain.JobIDUserAndStatus, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, getStatusLogPrefix, err)
	}

	q := table.Jobs.
		SELECT(
			table.Jobs.ID,
			table.Jobs.UserID,
			table.Jobs.Status,
		).
		FROM(table.Jobs).
		WHERE(mysqldialect.AND(
			table.Jobs.ID.EQ(mysqldialect.Blob(p.ID.Binary())),
			table.Jobs.UserID.EQ(mysqldialect.Blob(p.UserID.Binary())),
		))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s", logPrefix, getStatusLogPrefix), q)

	var out model.Jobs
	err := q.QueryContext(ctx, r.db, &out)
	if err != nil {
		return nil, fmt.Errorf("%s.%s: %s: %w", logPrefix, getStatusLogPrefix, queryContextLogPrefix, dberr.MapError(err))
	}

	return toIDUserAndStatusDomain(&out), nil
}

func (r *Job) ownedBy(j *domain.Job) mysqldialect.BoolExpression {
	// UserID is not included as UserID could be null for non-user jobs.
	return mysqldialect.AND(
		table.Jobs.ID.EQ(mysqldialect.Blob(j.ID.Binary())),
		table.Jobs.Status.EQ(mysqldialect.String(string(domain.JobRunning))),
		table.Jobs.LockedBy.EQ(mysqldialect.String(j.LockedBy)),
		table.Jobs.ClaimSeq.EQ(mysqldialect.Uint64((j.ClaimSeq))),
	)
}

func (r *Job) expired(types []domain.JobType) mysqldialect.BoolExpression {
	typeExprs := make([]mysqldialect.Expression, len(types))
	for i, t := range types {
		typeExprs[i] = mysqldialect.String(string(t))
	}

	return mysqldialect.AND(
		table.Jobs.Status.EQ(mysqldialect.String(string(domain.JobRunning))),
		table.Jobs.JobType.IN(typeExprs...),
		table.Jobs.AvailableAt.LT_EQ(mysqldialect.NOW(3)),
	)
}

func (r *Job) execFenced(ctx context.Context, log string, q mysqldialect.UpdateStatement) error {
	repository.LogQuery(ctx, fmt.Sprintf("%s: %s", log, execFencedLogPrefix), q)

	res, err := q.ExecContext(ctx, r.db)
	if err != nil {
		return fmt.Errorf("%s: %s: %w", log, execFencedLogPrefix, dberr.MapWriteError(err, jobUniqueKeys))
	}

	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("%s: %s: RowsAffected: %w", log, execFencedLogPrefix, dberr.MapWriteError(err, jobUniqueKeys))
	} else if n == 0 {
		return fmt.Errorf("%s: %s: %w", log, execFencedLogPrefix, domain.ErrLeaseLost)
	}

	return nil
}

// Claim locks and leases up to p.Limit due jobs of p.Type.
// It must run inside a transaction, or the FOR UPDATE locks are released immediately.
func (r *Job) Claim(ctx context.Context, p *domain.JobClaim) ([]*domain.Job, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%s.%s: %w", logPrefix, claimLogPrefix, err)
	}

	q1 := table.Jobs.
		SELECT(table.Jobs.ID).
		FROM(table.Jobs).
		WHERE(mysqldialect.AND(
			table.Jobs.Status.EQ(mysqldialect.String(string(domain.JobQueued))),
			table.Jobs.JobType.EQ(mysqldialect.String(string(p.Type))),
			table.Jobs.AvailableAt.LT_EQ(mysqldialect.NOW(3)),
			table.Jobs.Attempts.LT(table.Jobs.MaxAttempts),
		)).
		ORDER_BY(table.Jobs.AvailableAt).
		LIMIT(int64(p.Limit)).
		FOR(mysqldialect.UPDATE().SKIP_LOCKED())
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:select", logPrefix, claimLogPrefix), q1)

	var locked []model.Jobs
	if err := q1.QueryContext(ctx, r.db, &locked); err != nil {
		return nil, fmt.Errorf("%s.%s: select: %w", logPrefix, claimLogPrefix, dberr.MapError(err))
	}

	if len(locked) == 0 {
		return []*domain.Job{}, nil
	}

	ids := make([]mysqldialect.Expression, len(locked))
	for i, j := range locked {
		ids[i] = mysqldialect.Blob(j.ID.Binary())
	}

	q2 := table.Jobs.
		UPDATE().
		SET(
			table.Jobs.Status.SET(mysqldialect.String(string(domain.JobRunning))),
			table.Jobs.Attempts.SET(table.Jobs.Attempts.ADD(mysqldialect.Int(1))),
			table.Jobs.LockedBy.SET(mysqldialect.String(p.WorkerID)),
			table.Jobs.ClaimSeq.SET(table.Jobs.ClaimSeq.ADD(mysqldialect.Int(1))),
			table.Jobs.AvailableAt.SET(mysqldialect.NOW(3).ADD(
				mysqldialect.INTERVALe(mysqldialect.Int(p.Lease.Microseconds()), mysqldialect.MICROSECOND),
			)),
			table.Jobs.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
		).
		WHERE(table.Jobs.ID.IN(ids...))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:lease", logPrefix, claimLogPrefix), q2)

	if _, err := q2.ExecContext(ctx, r.db); err != nil {
		return nil, fmt.Errorf("%s.%s: lease: %w", logPrefix, claimLogPrefix, dberr.MapWriteError(err, jobUniqueKeys))
	}

	q3 := table.Jobs.
		SELECT(table.Jobs.AllColumns).
		FROM(table.Jobs).
		WHERE(table.Jobs.ID.IN(ids...)).
		ORDER_BY(table.Jobs.AvailableAt)
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, claimLogPrefix), q3)

	var rows []model.Jobs
	if err := q3.QueryContext(ctx, r.db, &rows); err != nil {
		return nil, fmt.Errorf("%s.%s: reload: %w", logPrefix, claimLogPrefix, dberr.MapError(err))
	}

	out := make([]*domain.Job, len(rows))
	for i := range rows {
		out[i] = toJobDomain(&rows[i])
	}
	return out, nil
}

// Complete marks the job succeeded. Call it inside the handler's transaction, as its first statement.
func (r *Job) Complete(ctx context.Context, j *domain.Job) error {
	if err := j.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, completeLogPrefix, err)
	}

	// `locked_by` records which worker finished the job, which is useful for debugging.
	// `locked_by` together with `finished_at`` points straight to that pod's logs.
	// Hence we don't clear `locked_by` on terminal states
	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s", logPrefix, completeLogPrefix),
		table.Jobs.
			UPDATE().
			SET(
				table.Jobs.Status.SET(mysqldialect.String(string(domain.JobSucceeded))),
				table.Jobs.ClaimSeq.SET(table.Jobs.ClaimSeq.ADD(mysqldialect.Int(1))),
				table.Jobs.FinishedAt.SET(mysqldialect.NOW(3)),
				table.Jobs.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
			).
			WHERE(r.ownedBy(j)),
	); err != nil {
		return err
	}

	q := table.Jobs.SELECT(
		table.Jobs.AllColumns,
	).FROM(table.Jobs).WHERE(mysqldialect.AND(
		table.Jobs.ID.EQ(mysqldialect.Blob(j.ID.Binary())),
		table.Jobs.UserID.EQ(mysqldialect.Blob(j.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, completeLogPrefix), q)

	var row model.Jobs
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, completeLogPrefix, err)
	}

	j.Status, j.ClaimSeq, j.UpdatedAt = row.Status, row.ClaimSeq, row.UpdatedAt
	if row.FinishedAt != nil {
		j.FinishedAt = *row.FinishedAt
	}

	return nil
}

func (r *Job) Release(ctx context.Context, j *domain.Job) error {
	if err := j.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, releaseLogPrefix, err)
	}

	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s", logPrefix, releaseLogPrefix),
		table.Jobs.
			UPDATE().
			SET(
				table.Jobs.Status.SET(mysqldialect.String(string(domain.JobQueued))),
				table.Jobs.LockedBy.SET(mysqldialect.StringExp(mysqldialect.NULL)),
				// the decrement can't go below zero,
				// as every claim increments attempts first.
				table.Jobs.Attempts.SET(table.Jobs.Attempts.SUB(mysqldialect.Int(1))),
				table.Jobs.ClaimSeq.SET(table.Jobs.ClaimSeq.ADD(mysqldialect.Int(1))),
				table.Jobs.AvailableAt.SET(mysqldialect.NOW(3)),
				table.Jobs.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
			).
			WHERE(r.ownedBy(j)),
	); err != nil {
		return err
	}

	q := table.Jobs.SELECT(
		table.Jobs.AllColumns,
	).FROM(table.Jobs).WHERE(mysqldialect.AND(
		table.Jobs.ID.EQ(mysqldialect.Blob(j.ID.Binary())),
		table.Jobs.UserID.EQ(mysqldialect.Blob(j.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, releaseLogPrefix), q)

	var row model.Jobs
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, releaseLogPrefix, err)
	}

	j.Status, j.Attempts, j.ClaimSeq, j.AvailableAt, j.UpdatedAt = row.Status, row.Attempts, row.ClaimSeq, row.AvailableAt, row.UpdatedAt
	if row.LockedBy != nil {
		j.LockedBy = *row.LockedBy
	}

	return nil
}

func (r *Job) ReQueue(ctx context.Context, j *domain.Job, delay time.Duration, cause string) error {
	if err := j.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, requeueLogPrefix, err)
	}

	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s", logPrefix, requeueLogPrefix),
		table.Jobs.
			UPDATE().
			SET(
				table.Jobs.Status.SET(mysqldialect.String(string(domain.JobQueued))),
				table.Jobs.LockedBy.SET(mysqldialect.StringExp(mysqldialect.NULL)),
				table.Jobs.AvailableAt.SET(mysqldialect.NOW(3).ADD(
					mysqldialect.INTERVALe(
						mysqldialect.Int(delay.Microseconds()),
						mysqldialect.MICROSECOND,
					),
				)),
				table.Jobs.ClaimSeq.SET(table.Jobs.ClaimSeq.ADD(mysqldialect.Int(1))),
				table.Jobs.LastError.SET(mysqldialect.String(
					utils.TruncateRunes(cause, maxLastErrorLen),
				)),
				table.Jobs.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
			).
			WHERE(r.ownedBy(j)),
	); err != nil {
		return err
	}

	q := table.Jobs.SELECT(
		table.Jobs.AllColumns,
	).FROM(table.Jobs).WHERE(mysqldialect.AND(
		table.Jobs.ID.EQ(mysqldialect.Blob(j.ID.Binary())),
		table.Jobs.UserID.EQ(mysqldialect.Blob(j.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, requeueLogPrefix), q)

	var row model.Jobs
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, requeueLogPrefix, err)
	}

	j.Status, j.AvailableAt, j.ClaimSeq, j.UpdatedAt = row.Status, row.AvailableAt, row.ClaimSeq, row.UpdatedAt
	if row.LockedBy != nil {
		j.LockedBy = *row.LockedBy
	}
	if row.LastError != nil {
		j.LastError = *row.LastError
	}

	return nil
}

func (r *Job) Fail(ctx context.Context, j *domain.Job, cause string) error {
	if err := j.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, failLogPrefix, err)
	}

	// `locked_by` records which worker finished the job, which is useful for debugging.
	// `locked_by` together with `finished_at`` points straight to that pod's logs.
	// Hence we don't clear `locked_by` on terminal states
	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s", logPrefix, failLogPrefix),
		table.Jobs.
			UPDATE().
			SET(
				table.Jobs.Status.SET(mysqldialect.String(string(domain.JobFailed))),
				table.Jobs.ClaimSeq.SET(table.Jobs.ClaimSeq.ADD(mysqldialect.Int(1))),
				table.Jobs.FinishedAt.SET(mysqldialect.NOW(3)),
				table.Jobs.LastError.SET(mysqldialect.String(utils.TruncateRunes(cause, maxLastErrorLen))),
				table.Jobs.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
			).
			WHERE(r.ownedBy(j)),
	); err != nil {
		return err
	}

	q := table.Jobs.SELECT(
		table.Jobs.AllColumns,
	).FROM(table.Jobs).WHERE(mysqldialect.AND(
		table.Jobs.ID.EQ(mysqldialect.Blob(j.ID.Binary())),
		table.Jobs.UserID.EQ(mysqldialect.Blob(j.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, failLogPrefix), q)

	var row model.Jobs
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, failLogPrefix, err)
	}

	j.Status, j.ClaimSeq, j.UpdatedAt = row.Status, row.ClaimSeq, row.UpdatedAt
	if row.FinishedAt != nil {
		j.FinishedAt = *row.FinishedAt
	}
	if row.LastError != nil {
		j.LastError = *row.LastError
	}

	return nil
}

func (r *Job) FailReaped(ctx context.Context, j *domain.Job, cause string) error {
	if err := j.Validate(); err != nil {
		return fmt.Errorf("%s.%s: %w", logPrefix, failReapedLogPrefix, err)
	}

	// `locked_by` records which worker finished the job, which is useful for debugging.
	// `locked_by` together with `finished_at`` points straight to that pod's logs.
	// Hence we don't clear `locked_by` on terminal states
	if err := r.execFenced(
		ctx,
		fmt.Sprintf("%s.%s", logPrefix, failReapedLogPrefix),
		table.Jobs.
			UPDATE().
			SET(
				table.Jobs.Status.SET(mysqldialect.String(string(domain.JobFailed))),
				table.Jobs.ClaimSeq.SET(table.Jobs.ClaimSeq.ADD(mysqldialect.Int(1))),
				table.Jobs.FinishedAt.SET(mysqldialect.NOW(3)),
				table.Jobs.LastError.SET(mysqldialect.String(utils.TruncateRunes(cause, maxLastErrorLen))),
				table.Jobs.UpdatedAt.SET(mysqldialect.TimestampT(r.now())),
			).
			WHERE(mysqldialect.AND(
				table.Jobs.ID.EQ(mysqldialect.Blob(j.ID.Binary())),
				table.Jobs.Status.EQ(mysqldialect.String(string(domain.JobRunning))),
				table.Jobs.ClaimSeq.EQ(mysqldialect.Uint64(j.ClaimSeq)),
			)),
	); err != nil {
		return err
	}

	q := table.Jobs.SELECT(
		table.Jobs.AllColumns,
	).FROM(table.Jobs).WHERE(mysqldialect.AND(
		table.Jobs.ID.EQ(mysqldialect.Blob(j.ID.Binary())),
		table.Jobs.UserID.EQ(mysqldialect.Blob(j.UserID.Binary())),
	))
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:reload", logPrefix, failReapedLogPrefix), q)

	var row model.Jobs
	if err := q.QueryContext(ctx, r.db, &row); err != nil {
		return fmt.Errorf("%s.%s: reload: %w", logPrefix, failReapedLogPrefix, err)
	}

	j.Status, j.ClaimSeq, j.UpdatedAt = row.Status, row.ClaimSeq, row.UpdatedAt
	if row.FinishedAt != nil {
		j.FinishedAt = *row.FinishedAt
	}
	if row.LastError != nil {
		j.LastError = *row.LastError
	}

	return nil
}

// ReapExpired locks expired jobs and requeues the ones having lease expired.
// For the ones whose retry limit exceeded, it takes snapshot and returns for handler to fail them.
// It must run inside a transaction, or the FOR UPDATE locks are released immediately.
func (r *Job) ReapExpired(ctx context.Context, types []domain.JobType, limit int) (requeued []*domain.Job, failed []*domain.Job, err error) {
	if len(types) == 0 {
		var ve apperr.ValidationError
		ve.Add("job_types", ErrJobTypesRequired)
		return nil, nil, fmt.Errorf("%s.%s: %w", logPrefix, reapExpiredLogPrefix, ve)
	}

	q1 := table.Jobs.
		SELECT(table.Jobs.AllColumns).
		WHERE(r.expired(types)).
		ORDER_BY(table.Jobs.AvailableAt).
		LIMIT(int64(limit)).
		FOR(mysqldialect.UPDATE().SKIP_LOCKED())
	repository.LogQuery(ctx, fmt.Sprintf("%s.%s:select", logPrefix, reapExpiredLogPrefix), q1)

	var locked []model.Jobs
	if err := q1.QueryContext(ctx, r.db, &locked); err != nil {
		return nil, nil, fmt.Errorf("%s.%s: select: %w", logPrefix, reapExpiredLogPrefix, dberr.MapError(err))
	}

	if len(locked) == 0 {
		return []*domain.Job{}, []*domain.Job{}, nil
	}

	requeued = make([]*domain.Job, 0)
	failed = make([]*domain.Job, 0)
	requeueIDs := make([]mysqldialect.Expression, 0)
	for _, j := range locked {
		job := toJobDomain(&j)
		if job.CanRetry() {
			requeued = append(requeued, job)
			requeueIDs = append(requeueIDs, mysqldialect.Blob(job.ID.Binary()))
		} else {
			failed = append(failed, job)
		}
	}

	if len(requeueIDs) > 0 {
		now := r.now()
		requeue := table.Jobs.
			UPDATE().
			SET(
				table.Jobs.Status.SET(mysqldialect.String(string(domain.JobQueued))),
				table.Jobs.ClaimSeq.SET(table.Jobs.ClaimSeq.ADD(mysqldialect.Int(1))),
				table.Jobs.LastError.SET(mysqldialect.String(domain.ErrLeaseExpired.Error())),
				table.Jobs.LockedBy.SET(mysqldialect.StringExp(mysqldialect.NULL)),
				table.Jobs.UpdatedAt.SET(mysqldialect.TimestampT(now)),
				// available_at is already in the past, so the job is claimable again immediately
			).
			WHERE(table.Jobs.ID.IN(requeueIDs...))
		repository.LogQuery(ctx, fmt.Sprintf("%s.%s:requeue", logPrefix, reapExpiredLogPrefix), requeue)

		if _, err := requeue.ExecContext(ctx, r.db); err != nil {
			return nil, nil, fmt.Errorf("%s.%s: requeue: %w", logPrefix, reapExpiredLogPrefix, dberr.MapWriteError(err, jobUniqueKeys))
		}

		for _, j := range requeued {
			j.Status = domain.JobQueued
			j.LastError = domain.ErrLeaseExpired.Error()
			j.LockedBy = ""
			j.UpdatedAt = now
		}
	}
	return requeued, failed, nil
}
