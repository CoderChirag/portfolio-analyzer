package jobsrepo

import "errors"

var (
	ErrJobTypesRequired = errors.New("no job types provided")
)
