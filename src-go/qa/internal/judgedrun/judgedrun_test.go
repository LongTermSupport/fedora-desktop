package judgedrun

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

type fakeRunner struct {
	res proc.Result
	err error
}

func (f fakeRunner) Run(context.Context, proc.Cmd) (proc.Result, error) { return f.res, f.err }

var gitLsFiles = proc.Cmd{Argv: []string{"git", "ls-files", "-z"}}

func TestARunTheRunnerCutShortIsAnErrorWhateverItsCode(t *testing.T) {
	for name, c := range map[string]struct {
		res  proc.Result
		want string
	}{
		"timed out, code 0":        {proc.Result{Stdout: "a\x00", TimedOut: true}, "did not finish within its bound"},
		"timed out, code -1":       {proc.Result{Code: -1, TimedOut: true}, "did not finish within its bound"},
		"leftover, code 0":         {proc.Result{Stdout: "a\x00", Leftover: true}, "left a process holding its output open"},
		"leftover, code 1":         {proc.Result{Code: 1, Leftover: true}, "left a process holding its output open"},
		"timed out with leftovers": {proc.Result{Code: -1, TimedOut: true, Leftover: true}, "did not finish within its bound"},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := Run(context.Background(), fakeRunner{res: c.res}, gitLsFiles)
			cut, isCut := errors.AsType[*CutShortError](err)
			if !isCut || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want a CutShortError saying %q", err, c.want)
			}
			if cut.Result != c.res || res != c.res {
				t.Fatalf("the cut-short result is not kept: %+v, %+v", cut.Result, res)
			}
		})
	}
}

func TestAStartFailureIsReturnedAsItIs(t *testing.T) {
	start := errors.New("exec: git not found")
	if _, err := Run(context.Background(), fakeRunner{err: start}, gitLsFiles); !errors.Is(err, start) {
		t.Fatalf("err %v", err)
	}
	if _, err := Run(context.Background(), fakeRunner{err: start}, gitLsFiles); errors.As(err, new(*CutShortError)) {
		t.Fatalf("a start failure read as a cut-short run: %v", err)
	}
}

func TestARunThatEndedOnItsOwnIsItsResult(t *testing.T) {
	for _, want := range []proc.Result{{Stdout: "a\x00"}, {Code: 1, Stderr: "fatal"}, {Code: 128}} {
		got, err := Run(context.Background(), fakeRunner{res: want}, gitLsFiles)
		if err != nil || got != want {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	}
}
