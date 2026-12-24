package wsi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func TestW14SystemMeansTheLocalesLanguage(t *testing.T) {
	cases := map[string]string{"": "en", "de_DE.UTF-8": "de", "C.UTF-8": "C.UTF-8", "pt_BR": "pt"}
	for lang, want := range cases {
		if got := systemLanguage(lang); got != want {
			t.Errorf("systemLanguage(%q) = %q, want %q", lang, got, want)
		}
	}
}

// Only a command that exited gave a status of its own; a command that could not start, ran out of
// time or was killed is told by its error, never by a status made up for it (issue #713's class).
func TestEndTextGivesAStatusOnlyForAnExit(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&execx.ExitError{Name: "x", Code: 3}, "exit 3"},
		{&execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL}, "x killed by SIGKILL"},
		{fmt.Errorf("wrapped: %w", &execx.NotInstalledError{Name: "x"}), "wrapped: "},
		{fmt.Errorf("run: %w", context.DeadlineExceeded), "run: context deadline exceeded"},
		{errors.New("other"), "other"},
	}
	for _, c := range cases {
		if got := endText(c.err, "exit %d"); !strings.HasPrefix(got, c.want) {
			t.Errorf("endText(%v) = %q, want it to start %q", c.err, got, c.want)
		}
	}
	if _, ok := exited(nil); ok {
		t.Error("no error is no exit status to read")
	}
	if code, ok := exited(&execx.ExitError{Name: "x", Code: 3}); !ok || code != 3 {
		t.Errorf("exited = %d, %v", code, ok)
	}
}
