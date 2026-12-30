package vmtest

import (
	"context"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// E1: help on stdout, exit 0; an unknown command is the usage on stderr and exit 64.
func TestE1HelpAndUnknownCommand(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}} {
		k := newKit(t)
		k.wantCode(k.run(args...), term.ExitOK)
		if !strings.HasPrefix(k.out.String(), "vmtest — host CLI") || k.err.Len() != 0 {
			t.Fatalf("%v: stdout %q stderr %q", args, k.out.String(), k.err.String())
		}
	}
	k := newKit(t)
	k.wantCode(k.run("frobnicate"), term.ExitUsage)
	if k.out.Len() != 0 || !strings.HasPrefix(k.err.String(), "vmtest — host CLI") ||
		!strings.HasSuffix(k.err.String(), "ERROR: unknown command: frobnicate\n") {
		t.Fatalf("stdout %q stderr %q", k.out.String(), k.err.String())
	}
}

// E4: a signal cancels the run's context with an InterruptError naming it; releasing the
// watch leaves the context uncancelled.
func TestE4SignalsCancelWithTheirCause(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	ctx, release := WithSignals(context.Background(), sigs)
	sigs <- syscall.SIGHUP
	<-ctx.Done()
	release()
	in, ok := errors.AsType[InterruptError](context.Cause(ctx))
	if !ok || in.Signal != syscall.SIGHUP {
		t.Fatalf("cause %v", context.Cause(ctx))
	}

	ctx, release = WithSignals(context.Background(), make(chan os.Signal))
	release()
	if ctx.Err() == nil {
		t.Fatal("releasing the watch did not end the context")
	}
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) {
		t.Fatalf("a release was reported as %v", cause)
	}
}

// E2: argument errors are usage errors, exit 64, and touch nothing.
func TestE2UsageErrors(t *testing.T) {
	cases := [][]string{
		{"fetch"},
		{"fetch", "a", "b"},
		{"build-base"},
		{"run"},
		{"verify"},
		{"refresh-base"},
		{"freshness-status", "--shallow"},
		{"freshness-status", "--deep", "x"},
		{"sweep", "x"},
		{"nightly", "x"},
		{"ensure-base"},
		{"member-up", "m1"},
		{"member-up", "m1", "k", "x"},
		{"member-ssh", "m1"},
		{"member-down"},
		{"run", "s", "--commit"},
		{"run", "s", "--bogus", "x"},
		{"run", "s", "--commit", testCommit, "--commit", testCommit},
		{"run", "s", "--github-account"},
	}
	for _, args := range cases {
		k := newKit(t)
		k.wantCode(k.run(args...), term.ExitUsage)
		if !strings.Contains(k.err.String(), "ERROR: ") || len(k.fake.Calls()) != 0 || k.out.Len() != 0 {
			t.Fatalf("%v: calls %d stdout %q stderr %q", args, len(k.fake.Calls()), k.out.String(), k.err.String())
		}
	}
}

// E4: a signal ends the command with 128+n, never 0, whatever the step returned.
func TestE4SignalExitStatus(t *testing.T) {
	for sig, want := range map[syscall.Signal]term.ExitCode{syscall.SIGINT: 130, syscall.SIGTERM: 143, syscall.SIGHUP: 129} {
		k := newKit(t)
		ctx, cancel := context.WithCancelCause(context.Background())
		cancel(InterruptError{Signal: sig})
		k.wantCode(k.runCtx(ctx, "member-down", "m1"), want)
		k.wantErr("interrupted")
	}
}

// E6: VMTEST_HELPERS_LIB is the helpers' PYTHONPATH, and the module runs with -P (B2).
func TestE6HelperSeam(t *testing.T) {
	k := newKit(t)
	k.run("ensure-base", "server-fast")
	c, ok := k.findCall("helpers.vmtest.validate_manifest")
	if !ok {
		t.Fatal("the validator was not run")
	}
	if c.Name != "python3" || c.Args[0] != "-P" || !strings.Contains(strings.Join(c.Env, " "), "PYTHONPATH=/opt/helpers") {
		t.Fatalf("got %s env %v", c.Line(), c.Env)
	}
	if got := stdinText(t, c); got != "{}\n" {
		t.Fatalf("the manifest was not on stdin: %q", got)
	}
	k.env["VMTEST_HELPERS_LIB"] = ""
	k.fake = &execx.Fake{}
	k.fake.OnFunc(helperArgv("validate_manifest"), k.validator)
	k.run("ensure-base", "server-fast")
	if c, ok := k.findCall("validate_manifest"); !ok || !strings.Contains(strings.Join(c.Env, " "), "PYTHONPATH=/usr/local/lib/ccy-helpers") {
		t.Fatalf("default helpers lib not used: %v", c.Env)
	}
}

// E6: a helper that a signal ended gave no answer, so the message names the helper that was cut
// short.
func TestE6AKilledHelperIsNamed(t *testing.T) {
	k := newKit(t)
	k.fake = &execx.Fake{}
	k.fake.OnError(helperArgv("validate_manifest"), &execx.ExitError{Name: "python3", Code: -1, Signal: syscall.SIGKILL})
	k.wantCode(k.run("ensure-base", "server-fast"), term.ExitFailure)
	if want := "run helpers.vmtest.validate_manifest: python3 killed by SIGKILL"; !strings.Contains(k.err.String(), want) {
		t.Fatalf("stderr %q does not say %q", k.err.String(), want)
	}
}
