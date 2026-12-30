// Package howended words how a failed command ended, for a message whose reader has already been
// shown the command's own output.
package howended

import (
	"errors"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Text is how the command behind err ended (its exit status, or the signal that ended it) without
// the output err carries. An error of another kind, such as a command that never ran, is its own
// text.
func Text(err error) string {
	exit, ok := errors.AsType[*execx.ExitError](err)
	if !ok {
		return err.Error()
	}
	return (&execx.ExitError{Name: exit.Name, Code: exit.Code, Signal: exit.Signal}).Error()
}
