package metadeploy

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// fakeTerminal is the controlling terminal as a test types into it: the typed lines, what the
// asker wrote, and how often the echo was turned off and back on.
type fakeTerminal struct {
	in       *strings.Reader
	out      bytes.Buffer
	echoOffs int
	restores int
	closed   bool
}

func (f *fakeTerminal) Read(p []byte) (int, error)  { return f.in.Read(p) }
func (f *fakeTerminal) Write(p []byte) (int, error) { return f.out.Write(p) }
func (f *fakeTerminal) Close() error                { f.closed = true; return nil }
func (f *fakeTerminal) EchoOff() (func() error, error) {
	f.echoOffs++
	return func() error { f.restores++; return nil }, nil
}

// ttyAsker is a TTYAsker on a fake terminal holding the typed lines.
func ttyAsker(fake *execx.Fake, tty *fakeTerminal) *TTYAsker {
	return &TTYAsker{
		Runner: fake,
		Open:   func() (Terminal, error) { return tty, nil },
		IsTTY:  func(any) bool { return true },
	}
}

func typed(lines string) *fakeTerminal { return &fakeTerminal{in: strings.NewReader(lines)} }

// The probe ignores a cached credential (-k with a command leaves the cache as it was), so only
// genuine passwordless sudo counts as needing no password.
func TestNeedsPasswordIsTheIgnoringCacheProbe(t *testing.T) {
	for _, c := range []struct {
		exit int
		want bool
	}{{0, false}, {1, true}} {
		fake := &execx.Fake{}
		fake.On([]string{"sudo", "-k", "-n", "true"}, execx.Result{ExitCode: c.exit})
		got, err := ttyAsker(fake, typed("")).NeedsPassword(context.Background())
		if err != nil || got != c.want {
			t.Errorf("probe exit %d: needs %v, %v; want %v", c.exit, got, err, c.want)
		}
	}
}

func TestNeedsPasswordReportsASudoThatDidNotRun(t *testing.T) {
	fake := &execx.Fake{}
	fake.OnError([]string{"sudo"}, errors.New("no sudo"))
	if _, err := ttyAsker(fake, typed("")).NeedsPassword(context.Background()); err == nil {
		t.Error("a sudo that could not start was taken for an answer")
	}
}

// With no controlling terminal there is nowhere to ask: the run fails closed, naming the step.
func TestAskWithNoTerminalFailsClosed(t *testing.T) {
	a := &TTYAsker{Runner: &execx.Fake{}, Open: func() (Terminal, error) { return nil, errors.New("no tty") }}
	_, err := a.Ask(context.Background())
	if err == nil {
		t.Fatal("asked with no terminal")
	}
	for _, w := range []string{"terminal", "sudo password", "no tty"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q lacks %q", err, w)
		}
	}
}

// A wrong password is asked again, within the bound; the right one is checked by sudo from a
// feed (never argv) and handed back, and nothing typed is written to the terminal.
func TestAskRetriesAWrongPasswordThenReturnsTheRightOne(t *testing.T) {
	const right = "throwaway-right-value"
	fake := &execx.Fake{}
	fake.OnFunc([]string{"sudo"}, func(c execx.Cmd) (execx.Result, error) {
		if c.Feed != nil && c.Feed.Secret.Is(right) {
			return execx.Result{}, nil
		}
		return execx.Result{ExitCode: 1}, nil
	})
	tty := typed("throwaway-wrong-value\n" + right + "\n")
	got, err := ttyAsker(fake, tty).Ask(context.Background())
	if err != nil || !got.Is(right) {
		t.Fatalf("Ask = %v, %v", got, err)
	}
	if tty.echoOffs != 2 || tty.restores != 2 || !tty.closed {
		t.Errorf("echo off %d, restored %d, closed %v", tty.echoOffs, tty.restores, tty.closed)
	}
	if strings.Contains(tty.out.String(), "throwaway") {
		t.Errorf("the terminal shows a typed value:\n%s", tty.out.String())
	}
	for _, c := range fake.Calls() {
		if strings.Contains(strings.Join(c.Args, " "), "throwaway") {
			t.Errorf("a value is in argv: %v", c.Args)
		}
	}
}

func TestAskGivesUpAfterItsTries(t *testing.T) {
	fake := &execx.Fake{}
	fake.On([]string{"sudo"}, execx.Result{ExitCode: 1})
	if _, err := ttyAsker(fake, typed("a\nb\nc\nd\n")).Ask(context.Background()); err == nil {
		t.Error("three wrong passwords were taken")
	}
}

func TestAskStopsOnASudoThatDidNotRun(t *testing.T) {
	fake := &execx.Fake{}
	fake.OnError([]string{"sudo"}, errors.New("no sudo"))
	_, err := ttyAsker(fake, typed("x\n")).Ask(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no sudo") {
		t.Errorf("err = %v", err)
	}
}
