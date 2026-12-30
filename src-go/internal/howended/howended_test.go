package howended_test

import (
	"errors"
	"fmt"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/howended"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func TestTextLeavesTheOutputOut(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"its own status":     {&execx.ExitError{Name: "rclone", Code: 3, Stderr: "a long log\n"}, "rclone exited 3"},
		"a signal":           {&execx.ExitError{Name: "gpg2", Code: -1, Signal: syscall.SIGKILL, Stderr: "half a log"}, "gpg2 killed by SIGKILL"},
		"wrapped":            {fmt.Errorf("copying: %w", &execx.ExitError{Name: "ssh", Code: 255, Stderr: "refused"}), "ssh exited 255"},
		"it never ran":       {&execx.NotInstalledError{Name: "ssh"}, (&execx.NotInstalledError{Name: "ssh"}).Error()},
		"another error":      {errors.New("no such thing"), "no such thing"},
		"no output captured": {&execx.ExitError{Name: "ssh", Code: 1}, "ssh exited 1"},
	} {
		t.Run(name, func(t *testing.T) {
			before := tc.err.Error()
			if got := howended.Text(tc.err); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if tc.err.Error() != before {
				t.Errorf("the error was changed: %q, was %q", tc.err.Error(), before)
			}
		})
	}
}
