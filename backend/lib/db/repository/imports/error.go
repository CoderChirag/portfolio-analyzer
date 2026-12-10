package importsrepo

import "errors"

var (
	ErrCodeMissing = errors.New("error code missing")
	ErrMsgMissing  = errors.New("error msg missing")

	ErrRowsTotalRequired = errors.New("total rows is required")
	ErrRowErrorsRequired = errors.New("import row errors required")
)
