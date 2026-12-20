// Package statuslib returns a child's status from another package, so its callers are judged by
// the fact it exports.
package statuslib

import (
	"errors"

	"fix/internal/execx"
)

// StatusOf is a run's exit status, the child's own, or an error.
func StatusOf(err error) (int, error) { // want StatusOf:"returns a child's exit status in result 0"
	if err == nil {
		return 0, nil
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		return exit.Code, nil
	}
	return 0, err
}
