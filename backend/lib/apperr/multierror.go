package apperr

import (
	"errors"
	"strings"
)

// MultiError collects multiple errors
type MultiError []error

func (me MultiError) Error() string {
	msgs := make([]string, len(me))
	for i, e := range me {
		msgs[i] = e.Error()
	}
	return strings.Join(msgs, "; ")
}

// Unwrap lets errors.Is / errors.As see every field error (Go 1.20+).
func (me MultiError) Unwrap() []error {
	out := make([]error, len(me))
	for i, e := range me {
		out[i] = e
	}
	return out
}

// Add records an error.
func (me *MultiError) Add(err error) {
	if err != nil {
		*me = append(*me, err)
	}
}

// Err returns nil when nothing was added, so callers can `return errs.Err()`.
func (me MultiError) Err() error {
	if len(me) == 0 {
		return nil
	}
	return me
}

// IsValidation reports whether err is (or wraps) a validation failure.
func IsMulti(err error) bool {
	var me MultiError
	return errors.As(err, &me)
}
