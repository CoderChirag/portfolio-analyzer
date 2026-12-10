package utils

import (
	"coderchirag/folio-tracker/lib/apperr"
	"errors"
	"strings"
)

func UnwrapValidationError(err error) (string, error) {
	var ve apperr.ValidationError
	if !errors.As(err, &ve) || len(ve) == 0 {
		var fe *apperr.FieldError
		if errors.As(err, &fe) {
			return fe.Field, fe.Err
		}
		return "", err
	}

	fields := make([]string, 0, len(ve))
	var me apperr.MultiError
	for _, fe := range ve {
		if fe == nil {
			continue
		}
		fields = append(fields, fe.Field)
		me.Add(fe.Err)
	}

	return strings.Join(fields, ", "), me
}
