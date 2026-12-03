package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func lines(input string) (*Lines, *bytes.Buffer) {
	var out bytes.Buffer
	return &Lines{In: strings.NewReader(input), Out: &out, Width: 80}, &out
}

// asker is Lines over input whose output the test does not read.
func asker(input string) *Lines {
	return &Lines{In: strings.NewReader(input), Out: &bytes.Buffer{}, Width: 80}
}

var here = Here("ccy", "Relabel")

// The answer cases of the relabel preflight (scripts/test-ccy-relabel-preflight.bash): Enter is
// the default, three answers that are neither y nor n give up, a bad answer then y is a yes.
func TestYesNo(t *testing.T) {
	cases := []struct {
		name, input string
		def, want   bool
		asked       int
	}{
		{"y", "y\n", false, true, 1},
		{"Yes", "Yes\n", false, true, 1},
		{"n", "n\n", true, false, 1},
		{"NO", "NO\n", true, false, 1},
		{"Enter alone is the default no", "\n", false, false, 1},
		{"Enter alone is the default yes", "\n", true, true, 1},
		{"spaces around the answer", "  y \n", false, true, 1},
		{"a bad answer then y", "maybe\ny\n", false, true, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l, out := lines(c.input)
			got, err := l.YesNo(t.Context(), here, "Run the fix now?", c.def)
			if err != nil || got != c.want {
				t.Fatalf("YesNo = %v, %v; want %v", got, err, c.want)
			}
			if n := strings.Count(out.String(), "Run the fix now?"); n != c.asked {
				t.Fatalf("asked %d times, want %d:\n%s", n, c.asked, out.String())
			}
		})
	}
}

func TestYesNoShowsTheDefaultAndTheHeading(t *testing.T) {
	l, out := lines("maybe\nn\n")
	if _, err := l.YesNo(t.Context(), here, "Run the fix now?", false); err != nil {
		t.Fatal(err)
	}
	want := "ccy › Relabel\n" + strings.Repeat("─", 24) + "\nRun the fix now? [y/N] " + "   Answer y or n.\n" + "Run the fix now? [y/N] "
	if out.String() != want {
		t.Fatalf("YesNo wrote\n%q\nwant\n%q", out.String(), want)
	}
	l, out = lines("y\n")
	if _, err := l.YesNo(t.Context(), here, "Start it?", true); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "Start it? [Y/n] ") {
		t.Fatalf("a default yes is shown as [Y/n]: %q", out.String())
	}
}

func TestYesNoGivesUpAfterThreeAnswers(t *testing.T) {
	l, out := lines("maybe\nwhat\nhuh\ny\n")
	_, err := l.YesNo(t.Context(), here, "Run the fix now?", false)
	gaveUp, ok := errors.AsType[*GaveUpError](err)
	if !ok || gaveUp.Tries != 3 {
		t.Fatalf("YesNo error = %v, want a give-up after 3", err)
	}
	if err.Error() != "no valid answer after 3 tries" {
		t.Fatalf("the give-up says %q", err.Error())
	}
	if n := strings.Count(out.String(), "Answer y or n."); n != 3 {
		t.Fatalf("each bad answer is re-asked: %d", n)
	}
}

func TestEndOfInputCancels(t *testing.T) {
	for _, input := range []string{"", "partial line with no newline"} {
		l, out := lines(input)
		_, err := l.YesNo(t.Context(), here, "Run the fix now?", false)
		if !errors.Is(err, ErrInputEnded) || !errors.Is(err, ErrCancelled) {
			t.Fatalf("YesNo at the end of input = %v, want ErrInputEnded", err)
		}
		if !strings.HasSuffix(out.String(), "\n") {
			t.Fatalf("the end of input leaves the prompt line open: %q", out.String())
		}
	}
}

// cancelOnPrompt is an Out that cancels the question's context once the prompt is drawn, as a
// signal caught by SignalContext does while the person has not answered.
type cancelOnPrompt struct {
	prompt string
	cancel context.CancelCauseFunc
	cause  error
	seen   strings.Builder
}

func (w *cancelOnPrompt) Write(p []byte) (int, error) {
	w.seen.Write(p)
	if strings.HasSuffix(w.seen.String(), w.prompt) {
		w.cancel(w.cause)
	}
	return len(p), nil
}

// A question waiting on input that never comes ends when its context does (Ctrl-C, TERM),
// with the context's cause, and counts as a cancel.
func TestACancelledContextEndsAWaitingQuestion(t *testing.T) {
	in, feed := io.Pipe()
	t.Cleanup(func() {
		if err := feed.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithCancelCause(t.Context())
	signal := errors.New("interrupt")
	l := &Lines{In: in, Out: &cancelOnPrompt{prompt: "Q? [y/N] ", cancel: cancel, cause: signal}}
	_, err := l.YesNo(ctx, here, "Q?", false)
	if !errors.Is(err, ErrCancelled) || !errors.Is(err, signal) {
		t.Fatalf("YesNo after the context ended = %v, want a cancel with its cause", err)
	}
	if _, err := l.Ask(ctx, here, "Name", nil); !errors.Is(err, signal) {
		t.Fatalf("a question asked on an ended context = %v", err)
	}
}

func TestQuestionsShareTheInput(t *testing.T) {
	l := asker("y\nwork\n2\n")
	yes, err := l.YesNo(t.Context(), here, "Q?", false)
	if err != nil || !yes {
		t.Fatalf("YesNo = %v, %v", yes, err)
	}
	if name, err := l.Ask(t.Context(), here, "Name", nil); err != nil || name != "work" {
		t.Fatalf("Ask = %q, %v", name, err)
	}
	if pick, err := l.Choose(t.Context(), here, "Pick", []Choice{{Key: "1", Label: "a"}, {Key: "2", Label: "b"}}); err != nil || pick != "2" {
		t.Fatalf("Choose = %q, %v", pick, err)
	}
}

func TestATriesSettingIsKept(t *testing.T) {
	l := asker("x\nx\n")
	l.Tries = 2
	if _, err := l.YesNo(t.Context(), here, "Q?", false); !strings.Contains(fmt.Sprint(err), "after 2 tries") {
		t.Fatalf("Tries 2 = %v", err)
	}
}

func TestNoHeadingIsRefusedBeforeReading(t *testing.T) {
	l, out := lines("y\n")
	if _, err := l.YesNo(t.Context(), Heading{}, "Q?", false); !errors.Is(err, ErrNoHeading) {
		t.Fatalf("YesNo with no heading = %v", err)
	}
	if _, err := l.Ask(t.Context(), Heading{}, "Name", nil); !errors.Is(err, ErrNoHeading) {
		t.Fatalf("Ask with no heading = %v", err)
	}
	if _, err := l.Choose(t.Context(), Heading{}, "Pick", []Choice{{Key: "1", Label: "a"}}); !errors.Is(err, ErrNoHeading) {
		t.Fatalf("Choose with no heading = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a refused question drew: %q", out.String())
	}
}

func TestAskRepromptsUntilTheCheckPasses(t *testing.T) {
	l, out := lines("bad name\nwork\n")
	check := func(s string) error {
		if strings.Contains(s, " ") {
			return errors.New("a name has no spaces")
		}
		return nil
	}
	got, err := l.Ask(t.Context(), Here("ccy", "Token"), "Token name", check)
	if err != nil || got != "work" {
		t.Fatalf("Ask = %q, %v", got, err)
	}
	if !strings.Contains(out.String(), "Token name: ") || !strings.Contains(out.String(), "   a name has no spaces\n") {
		t.Fatalf("Ask wrote %q", out.String())
	}
	if got, err := asker("anything\n").Ask(t.Context(), Here("ccy"), "Text", nil); err != nil || got != "anything" {
		t.Fatalf("Ask with no check = %q, %v", got, err)
	}
}

var tokenMenu = []Choice{{Key: "1", Label: "fresh (expires: 2027-10-21)"}, {Key: "d", Label: "Use the Desktop account"}}

// The menu cases of scripts/test-ccy-token-mode.bash: a valid pick selects, the Desktop line is
// a visible choice, EOF cancels, runaway invalid input gives up.
func TestLinesChoose(t *testing.T) {
	l, out := lines("1\n")
	got, err := l.Choose(t.Context(), Here("cc", "Token"), "Choose a token", tokenMenu)
	if err != nil || got != "1" {
		t.Fatalf("Choose = %q, %v", got, err)
	}
	want := "cc › Token\n" + strings.Repeat("─", 24) + "\n  1) fresh (expires: 2027-10-21)\n  d) Use the Desktop account\nChoose a token: "
	if out.String() != want {
		t.Fatalf("Choose wrote\n%q\nwant\n%q", out.String(), want)
	}
	if got, err := asker("d\n").Choose(t.Context(), Here("cc", "Token"), "Choose a token", tokenMenu); err != nil || got != "d" {
		t.Fatalf("the Desktop line = %q, %v", got, err)
	}
	if _, err := asker("").Choose(t.Context(), Here("cc", "Token"), "Choose a token", tokenMenu); !errors.Is(err, ErrInputEnded) {
		t.Fatalf("EOF at the menu = %v", err)
	}
	l, out = lines("9\n9\n9\n9\n9\n9\n")
	if _, err := l.Choose(t.Context(), Here("cc", "Token"), "Choose a token", tokenMenu); !strings.Contains(fmt.Sprint(err), "after 3 tries") {
		t.Fatalf("runaway invalid input = %v", err)
	}
	if !strings.Contains(out.String(), "   Choose one of: 1, d.\n") {
		t.Fatalf("a bad pick names the choices: %q", out.String())
	}
}

func TestChooseRefusesAMenuThatCannotBeAnswered(t *testing.T) {
	bad := [][]Choice{nil, {{Key: "", Label: "x"}}, {{Key: "1", Label: ""}}, {{Key: "1", Label: "a"}, {Key: "1", Label: "b"}}}
	for _, menu := range bad {
		if _, err := asker("1\n").Choose(t.Context(), Here("cc"), "Pick", menu); err == nil {
			t.Errorf("Choose accepted the menu %+v", menu)
		}
	}
}

func TestAFailedWriteIsAnError(t *testing.T) {
	l := &Lines{In: strings.NewReader("y\n"), Out: brokenWriter{}}
	if _, err := l.YesNo(t.Context(), here, "Q?", false); err == nil {
		t.Fatal("a question nobody could see was answered")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestAReadThatFailsIsAnError(t *testing.T) {
	broken := errors.New("read failed")
	l := &Lines{In: failingReader{broken}, Out: &bytes.Buffer{}}
	if _, err := l.YesNo(t.Context(), here, "Q?", false); !errors.Is(err, broken) || errors.Is(err, ErrInputEnded) {
		t.Fatalf("a failed read = %v", err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

// echoSwitch is a terminal's echo for Secret: how often it was turned off and put back, and
// whether it was off when each line was read.
type echoSwitch struct {
	off, restored int
	failOff       error
}

func (e *echoSwitch) turnOff() (func() error, error) {
	if e.failOff != nil {
		return nil, e.failOff
	}
	e.off++
	return func() error { e.restored++; return nil }, nil
}

func TestSecretReadsWithTheEchoOffAndAsksAgainOnARefusal(t *testing.T) {
	echo := &echoSwitch{}
	l, out := lines("wrong\nright\n")
	l.EchoOff = echo.turnOff
	got, err := l.Secret(t.Context(), here, "Password", func(s string) error {
		if s != "right" {
			return errors.New("not accepted")
		}
		return nil
	})
	if err != nil || got != "right" {
		t.Fatalf("Secret = %q, %v", got, err)
	}
	if echo.off != 2 || echo.restored != 2 {
		t.Fatalf("echo off %d times, restored %d", echo.off, echo.restored)
	}
	if strings.Contains(out.String(), "right") || strings.Contains(out.String(), "wrong") ||
		!strings.Contains(out.String(), "Password: \n   not accepted\nPassword: \n") {
		t.Fatalf("Secret wrote %q", out.String())
	}
}

func TestSecretPutsTheEchoBackWhenTheQuestionEnds(t *testing.T) {
	echo := &echoSwitch{}
	l := asker("")
	l.EchoOff = echo.turnOff
	if _, err := l.Secret(t.Context(), here, "Password", nil); !errors.Is(err, ErrInputEnded) {
		t.Fatalf("Secret at the end of input = %v", err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(errors.New("interrupt"))
	if _, err := asker("x\n").Secret(ctx, here, "Password", nil); err == nil {
		t.Fatal("a cancelled Secret with no EchoOff answered")
	}
	l = asker("x\n")
	l.EchoOff = echo.turnOff
	if _, err := l.Secret(ctx, here, "Password", nil); !errors.Is(err, ErrCancelled) {
		t.Fatalf("Secret on an ended context = %v", err)
	}
	if echo.off != echo.restored || echo.off == 0 {
		t.Fatalf("echo off %d times, restored %d", echo.off, echo.restored)
	}
}

func TestSecretRefusesToAskWithTheEchoOn(t *testing.T) {
	l, out := lines("x\n")
	if _, err := l.Secret(t.Context(), here, "Password", nil); !errors.Is(err, ErrNoEchoOff) {
		t.Fatalf("Secret with no EchoOff = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a refused secret drew %q", out.String())
	}
	l = asker("x\n")
	broken := errors.New("not a terminal")
	l.EchoOff = (&echoSwitch{failOff: broken}).turnOff
	if _, err := l.Secret(t.Context(), here, "Password", nil); !errors.Is(err, broken) {
		t.Fatalf("Secret whose echo cannot be turned off = %v", err)
	}
}

// Close ends the reader of In and waits for it; after it the input has ended.
func TestCloseEndsTheReader(t *testing.T) {
	l := asker("y\nmore\n")
	if yes, err := l.YesNo(t.Context(), here, "Q?", false); err != nil || !yes {
		t.Fatalf("YesNo = %v, %v", yes, err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("a second Close = %v", err)
	}
	if _, err := l.Ask(t.Context(), here, "Name", nil); !errors.Is(err, ErrInputEnded) {
		t.Fatalf("Ask after Close = %v, want ErrInputEnded", err)
	}
	if err := asker("").Close(); err != nil {
		t.Fatalf("Close of a Lines that never read = %v", err)
	}
}

// A read cancelled while In blocks ends when In does: Close waits for it once In is closed.
func TestCloseWaitsForACancelledRead(t *testing.T) {
	in, feed := io.Pipe()
	ctx, cancel := context.WithCancelCause(t.Context())
	l := &Lines{In: in, Out: &cancelOnPrompt{prompt: "Q? [y/N] ", cancel: cancel, cause: errors.New("interrupt")}}
	if _, err := l.YesNo(ctx, here, "Q?", false); !errors.Is(err, ErrCancelled) {
		t.Fatalf("YesNo = %v, want a cancel", err)
	}
	if err := feed.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}

// Width zero is no limit, as Lines says: the heading is drawn whole on one line, never wrapped to
// a column or two (the class "a zero width wraps the heading to two cells", which a caller that
// leaves Width unset met; every Lines question draws through the one heading call).
func TestAZeroWidthDoesNotWrapTheHeading(t *testing.T) {
	var out bytes.Buffer
	l := &Lines{In: strings.NewReader("1\n"), Out: &out}
	h := Here("teamchat", "seat handle", "which LXC seat of the team placed for this checkout")
	if _, err := l.Choose(t.Context(), h, "Seat", []Choice{{Key: "1", Label: "A free seat of alpha"}}); err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(out.String(), "\n")
	if first != "teamchat › seat handle › which LXC seat of the team placed for this checkout" {
		t.Fatalf("the heading's first line: %q (all: %q)", first, out.String())
	}
}
