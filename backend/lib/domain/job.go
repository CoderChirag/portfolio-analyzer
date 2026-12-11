package domain

import (
	"coderchirag/folio-tracker/lib/apperr"
	"coderchirag/folio-tracker/lib/utils"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits mirror the jobs table columns.
const (
	jobTypeMaxLen      = 64   // VARCHAR(64) ascii
	jobDedupeKeyMaxLen = 255  // VARCHAR(255) ascii
	jobLockedByMaxLen  = 128  // VARCHAR(128), counted in characters
	jobLastErrorMaxLen = 2048 // VARCHAR(2048), counted in characters
)

const DefaultJobMaxAttempts = 5

// JobType names a handler in the worker's registry.
type JobType string

const (
	JobImportProcess JobType = "import.process"
)

func (j JobType) Value() (driver.Value, error) {
	return string(j), nil
}

func (j JobType) IsValid() bool {
	switch j {
	case JobImportProcess:
		return true
	}
	return false
}

type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobRunning   JobStatus = "running"
	JobSucceeded JobStatus = "succeeded"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

func (j JobStatus) Value() (driver.Value, error) {
	return string(j), nil
}

func (s JobStatus) IsValid() bool {
	switch s {
	case JobQueued, JobRunning, JobSucceeded, JobFailed, JobCancelled:
		return true
	}
	return false
}

func (s JobStatus) String() string {
	return string(s)
}

// IsTerminal reports whether the job will never run again. The repository clears
// dedupe_key on these, so the same work can be queued again later.
func (s JobStatus) IsTerminal() bool {
	switch s {
	case JobCancelled, JobFailed, JobSucceeded:
		return true
	}
	return false
}

var (
	ErrJobIDRequired        = errors.New("job id is required")
	ErrJobTypeInvalid       = errors.New("job type must be dot-separated lowercase words, at most 64 characters")
	ErrJobPayloadInvalid    = errors.New("payload must be a JSON object")
	ErrJobDedupeKeyInvalid  = errors.New("dedupe key must be at most 255 printable ASCII characters without spaces")
	ErrJobUserInvalid       = errors.New("user id is invalid")
	ErrJobStatusInvalid     = errors.New("invalid job status")
	ErrJobAttemptsInvalid   = errors.New("attempts must be between 0 and max attempts, and max attempts at least 1")
	ErrJobAvailableRequired = errors.New("available time is required")
	ErrWorkerIDInvalid      = errors.New("worker id invalid")
	ErrJobLockedByTooLong   = errors.New("locked by must be at most 128 characters")
	ErrJobLastErrorTooLong  = errors.New("last error must be at most 2048 characters")
	ErrJobImportRequired    = errors.New("import is required")
	ErrDuplicateJob         = errors.New("duplicate job")

	ErrLeaseLost    = errors.New("lease lost")
	ErrLeaseExpired = errors.New("lease expired")

	ErrJobLimitInvalid         = errors.New("job limit invalid")
	ErrJobLeaseDurationInvalid = errors.New("job lease duration invalid")
)

// Job is one unit of background work. Its business outcome lives elsewhere (e.g. imports).
type Job struct {
	ID          ID
	Type        JobType
	Payload     JSON
	DedupeKey   string
	UserID      ID
	Status      JobStatus
	Attempts    uint16
	MaxAttempts uint16
	AvailableAt time.Time
	LockedBy    string
	ClaimSeq    uint64
	LastError   string
	FinishedAt  time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type JobParams struct {
	Type        JobType
	Payload     any    // marshaled to JSON; must encode as an object
	DedupeKey   string // empty means no dedup
	UserID      ID
	MaxAttempts uint16    // 0 means DefaultJobMaxAttempts
	AvailableAt time.Time // earliest run time; pass the clock's now to run immediately
}

var (
	jobTypePattern   = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	dedupeKeyPattern = regexp.MustCompile(`^[\x21-\x7E]+$`)
)

// NewJob validates input and returns a queued job with a fresh ID.
// On failure it returns apperr.ValidationError listing every invalid field.
func NewJob(p *JobParams) (*Job, error) {
	payload, err := json.Marshal(p.Payload)
	if err != nil {
		var errs apperr.ValidationError
		errs.Add("payload", ErrJobPayloadInvalid)
		return nil, errs.Err()
	}

	j := &Job{
		ID:          NewID(),
		Type:        p.Type,
		Payload:     payload,
		DedupeKey:   strings.TrimSpace(p.DedupeKey),
		UserID:      p.UserID,
		Status:      JobQueued,
		MaxAttempts: p.MaxAttempts,
	}

	if j.MaxAttempts == 0 {
		j.MaxAttempts = DefaultJobMaxAttempts
	}
	if err := j.Validate(); err != nil {
		return nil, err
	}

	return j, nil
}

// Validate mirrors the table's CHECK constraints and column limits.
func (j *Job) Validate() error {
	var errs apperr.ValidationError

	if len(j.Type) > jobTypeMaxLen || !jobTypePattern.MatchString(string(j.Type)) {
		errs.Add("type", ErrJobTypeInvalid)
	}

	if !j.Payload.IsObject() {
		errs.Add("payload", ErrJobPayloadInvalid)
	}

	if j.DedupeKey != "" &&
		(len(j.DedupeKey) > jobDedupeKeyMaxLen || !dedupeKeyPattern.MatchString(j.DedupeKey)) {
		errs.Add("dedupeKey", ErrJobDedupeKeyInvalid)
	}

	if j.UserID.IsZero() {
		errs.Add("user", ErrJobUserInvalid)
	}

	if !j.Status.IsValid() {
		errs.Add("status", ErrJobStatusInvalid)
	}

	if j.MaxAttempts == 0 || j.Attempts > j.MaxAttempts {
		errs.Add("attempts", ErrJobAttemptsInvalid)
	}

	if j.LockedBy != "" && utf8.RuneCountInString(j.LockedBy) > jobLockedByMaxLen {
		errs.Add("lockedBy", ErrJobLockedByTooLong)
	}

	if j.LastError != "" && utf8.RuneCountInString(j.LastError) > jobLastErrorMaxLen {
		errs.Add("lastError", ErrJobLastErrorTooLong)
	}

	return errs.Err()
}

func (j *Job) CanRetry() bool {
	return j.Attempts < j.MaxAttempts
}

// JobErrorText fits a handler's error into last_error. Error text is unbounded
// (wrapped driver errors, file content), so it is cut rather than rejected.
func JobErrorText(err error) string {
	return utils.TruncateRunes(err.Error(), jobLastErrorMaxLen)
}

type ImportJob struct {
	*Job
	Import *ImportWithRowErrors
}

// ImportJobPayload is the payload of an import.process job.
type ImportJobPayload struct {
	RequestID string `json:"requestId,omitempty"`
	ImportID  ID     `json:"importId"`
}

// NewImportJob queues processing of imp. The dedupe key allows one active job per import.
func NewImportJob(imp *Import, requestID string) (*ImportJob, error) {
	if imp == nil {
		var errs apperr.ValidationError
		errs.Add("import", ErrJobImportRequired)
		return nil, errs.Err()
	}
	if err := imp.Validate(); err != nil {
		return nil, err
	}

	userID := imp.UserID
	out := &ImportJob{
		Import: &ImportWithRowErrors{
			Import: imp,
		},
	}
	t := JobImportProcess
	j, err := NewJob(&JobParams{
		Type: t,
		Payload: ImportJobPayload{
			RequestID: requestID,
			ImportID:  imp.ID,
		},
		DedupeKey: GetJobDedupeKey(t, imp.ID.String()),
		UserID:    userID,
	})
	if err != nil {
		return nil, err
	}

	out.Job = j
	return out, nil
}

func GetJobDedupeKey(t JobType, id string) string {
	return string(t) + ":" + id
}

type JobClaim struct {
	WorkerID string
	Type     JobType
	Limit    int
	Lease    time.Duration
}

func (j *JobClaim) Validate() error {
	var errs apperr.ValidationError
	if j.WorkerID == "" {
		errs.Add("workerId", ErrWorkerIDInvalid)
	}

	if !j.Type.IsValid() {
		errs.Add("type", ErrJobTypeInvalid)
	}

	if j.Limit == 0 {
		errs.Add("limit", ErrJobLimitInvalid)
	}

	if j.Lease == 0 {
		errs.Add("lease", ErrJobLeaseDurationInvalid)
	}

	return errs.Err()
}
