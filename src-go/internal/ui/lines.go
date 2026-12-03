package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/stdinread"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// ErrInputEnded is the input ending before an answer (Ctrl-D, or no more piped input): the
// person left the question, so it is a cancel, and nothing was changed.
var ErrInputEnded = fmt.Errorf("%w: the input ended", ErrCancelled)

// DefaultTries is how many answers a question takes before it gives up
// (CLAUDE/InteractiveScripts.md rule 2).
const DefaultTries = 3

// GaveUpError is a question that got no valid answer in its tries.
type GaveUpError struct{ Tries int }

func (e *GaveUpError) Error() string { return fmt.Sprintf("no valid answer after %d tries", e.Tries) }

// Choice is one line of a numbered menu: the key typed to choose it, printed beside its label.
type Choice struct {
	Key, Label string
}

// Lines asks plain line questions: a prompt on Out, one line read from In. They are the
// launcher's questions (Plan 00191 decision D5) where gum would be a second dependency and the
// answers can be piped. Each validates strictly and asks again on a bad answer, at most Tries
// times (DefaultTries when zero); the end of input cancels, and so does the end of the
// question's context (a signal SignalContext caught), with the context's cause. Every question
// draws its heading first and refuses to ask without one (ErrNoHeading).
//
// In is read by one goroutine, a line at a time and only when a question asks for one; a read
// that a cancel abandoned is the answer to the next question. That goroutine waits for the
// next question for as long as the process runs.
//
// A piped answer is bounded and a typed one is not (issue #260): when In is not a terminal, each
// line is waited for through stdinread.Await, so after a second with nothing the question says on
// Err that it is waiting, and after stdinread.PipedGiveUp with nothing it fails (an open pipe
// nothing writes to would otherwise hold the command for ever); a slow script that sends each
// answer within the bound is answered. A terminal is a person, who may think as long as needed.
type Lines struct {
	In  io.Reader
	Out io.Writer
	// Width is the width the heading wraps to (no limit when zero); Colour (at the end) draws
	// its crumbs in colour.
	Width int
	Tries int
	// EchoOff turns the terminal's echo off for a Secret's line and returns what puts it back
	// (ttyecho.Off); with none, Secret refuses to ask.
	EchoOff func() (restore func() error, err error)
	// Prog names the command in the notice of a piped answer that has not come; Err is where it
	// goes (stderr when nil); Clock times it (the real clock when nil); IsTerminal tells a
	// terminal In from a pipe (term.FileIsTerminal when nil).
	Prog       string
	Err        io.Writer
	Clock      stdinread.Clock
	IsTerminal func(any) bool

	want    chan struct{}
	replies chan lineRead
	// read is closed when the reader of In has ended, which Close waits for.
	read    chan struct{}
	ended   *lineRead
	pending bool

	Colour bool
}

// lineRead is one read of In: a line, or the error that ended the input.
type lineRead struct {
	line string
	err  error
}

// YesNo is a [y/N] (or [Y/n]) question: y, yes, n or no in any of their usual cases, or Enter
// for the default.
func (l *Lines) YesNo(ctx context.Context, h Heading, question string, defaultYes bool) (bool, error) {
	hint := "[y/N]"
	if defaultYes {
		hint = "[Y/n]"
	}
	var answer bool
	err := l.ask(ctx, h, "", question+" "+hint+" ", func(reply string) (string, bool) {
		switch reply {
		case "y", "Y", "yes", "Yes", "YES":
			answer = true
		case "n", "N", "no", "No", "NO":
			answer = false
		case "":
			answer = defaultYes
		default:
			return "Answer y or n.", false
		}
		return "", true
	})
	return answer, err
}

// Ask is a line of text that check accepts (any line when check is nil); check's error is
// what the person is shown before the question is asked again.
func (l *Lines) Ask(ctx context.Context, h Heading, prompt string, check func(string) error) (string, error) {
	var answer string
	err := l.ask(ctx, h, "", prompt+": ", func(reply string) (string, bool) {
		if check != nil {
			if err := check(reply); err != nil {
				return err.Error(), false
			}
		}
		answer = reply
		return "", true
	})
	return answer, err
}

// ErrNoEchoOff is a Secret asked of Lines with no EchoOff: the answer would be shown.
var ErrNoEchoOff = errors.New("ui: a secret needs the echo turned off (Lines.EchoOff)")

// Secret is Ask for a line that must not be shown (a password): the echo is off while each try is
// read and put back after it, however the read ends, and the Enter the terminal did not echo is
// written in its place.
func (l *Lines) Secret(ctx context.Context, h Heading, prompt string, check func(string) error) (string, error) {
	if l.EchoOff == nil {
		return "", ErrNoEchoOff
	}
	var answer string
	err := l.askWith(ctx, h, "", prompt+": ", l.readSecret, func(reply string) (string, bool) {
		if check != nil {
			if err := check(reply); err != nil {
				return err.Error(), false
			}
		}
		answer = reply
		return "", true
	})
	return answer, err
}

// Choose is a numbered menu: each choice on its own line with its key, the key typed back. The
// keys must be distinct and every line labelled.
func (l *Lines) Choose(ctx context.Context, h Heading, prompt string, choices []Choice) (string, error) {
	if err := checkMenu(choices); err != nil {
		return "", err
	}
	var menu strings.Builder
	keys := make([]string, len(choices))
	for i, c := range choices {
		fmt.Fprintf(&menu, "  %s) %s\n", c.Key, c.Label)
		keys[i] = c.Key
	}
	var answer string
	err := l.ask(ctx, h, menu.String(), prompt+": ", func(reply string) (string, bool) {
		if !slices.Contains(keys, reply) {
			return "Choose one of: " + strings.Join(keys, ", ") + ".", false
		}
		answer = reply
		return "", true
	})
	return answer, err
}

func checkMenu(choices []Choice) error {
	if len(choices) == 0 {
		return errors.New("ui: a menu with no choices")
	}
	seen := map[string]bool{}
	for _, c := range choices {
		if c.Key == "" || strings.TrimSpace(c.Label) == "" {
			return fmt.Errorf("ui: a menu line needs a key and a label: %+v", c)
		}
		if seen[c.Key] {
			return fmt.Errorf("ui: the menu key %q is on two lines", c.Key)
		}
		seen[c.Key] = true
	}
	return nil
}

// Close ends the reader of In and waits for it; after it the input has ended. A read a
// cancelled question left waiting on In ends only when In's Read returns, so an In that
// blocks (a terminal) is closed first.
func (l *Lines) Close() error {
	if l.want != nil {
		close(l.want)
		<-l.read
		l.want = nil
	}
	l.ended = &lineRead{err: io.EOF}
	return nil
}

// ask draws the heading and the body once, then asks the prompt until judge accepts a reply,
// showing judge's complaint after each one it refuses.
func (l *Lines) ask(ctx context.Context, h Heading, body, prompt string, judge func(reply string) (complaint string, ok bool)) error {
	return l.askWith(ctx, h, body, prompt, l.readLine, judge)
}

// askWith is ask with each reply read by read.
func (l *Lines) askWith(ctx context.Context, h Heading, body, prompt string, read func(context.Context) (string, error), judge func(reply string) (complaint string, ok bool)) error {
	width := l.Width
	if width <= 0 {
		width = math.MaxInt32
	}
	heading, err := h.Draw(l.Colour, width)
	if err != nil {
		return err
	}
	if err := l.write(heading + "\n" + body); err != nil {
		return err
	}
	tries := l.Tries
	if tries <= 0 {
		tries = DefaultTries
	}
	for range tries {
		if err := l.write(prompt); err != nil {
			return err
		}
		reply, err := read(ctx)
		if err != nil {
			return err
		}
		complaint, ok := judge(reply)
		if ok {
			return nil
		}
		if err := l.write("   " + complaint + "\n"); err != nil {
			return err
		}
	}
	return &GaveUpError{Tries: tries}
}

// readLine is one line, trimmed of surrounding spaces. A line the input ends inside is not an
// answer: the end of input cancels, as does the end of ctx, whichever comes first.
func (l *Lines) readLine(ctx context.Context) (string, error) {
	if ctx.Err() != nil {
		return "", fmt.Errorf("%w: %w", ErrCancelled, context.Cause(ctx))
	}
	got := l.ended
	if got == nil {
		r, err := l.nextLine(ctx)
		if err != nil {
			return "", err
		}
		got = &r
	}
	line, err := got.line, got.err
	switch {
	case errors.Is(err, io.EOF):
		if writeErr := l.write("\n"); writeErr != nil {
			return "", writeErr
		}
		return "", ErrInputEnded
	case err != nil:
		return "", fmt.Errorf("read the answer: %w", err)
	}
	return strings.TrimSpace(line), nil
}

// nextLine asks the reader of In (started on the first question) for a line and waits for it;
// a read that ended the input is kept as the answer to every later question.
func (l *Lines) nextLine(ctx context.Context) (lineRead, error) {
	if l.want == nil {
		l.want, l.replies, l.read = make(chan struct{}), make(chan lineRead, 1), make(chan struct{})
		go readLines(bufio.NewReader(l.In), l.want, l.replies, l.read)
	}
	if !l.pending {
		l.want <- struct{}{}
		l.pending = true
	}
	r, err := l.awaitLine(ctx)
	if err != nil {
		return lineRead{}, err
	}
	l.pending = false
	if r.err != nil {
		l.ended = &r
	}
	return r, nil
}

// awaitLine is the next line the reader of In sends: from a terminal, whenever it comes; from
// anything else, through stdinread.Await's notice and bound (see Lines). The end of ctx cancels.
func (l *Lines) awaitLine(ctx context.Context) (lineRead, error) {
	cancelled := func() error { return fmt.Errorf("%w: %w", ErrCancelled, context.Cause(ctx)) }
	isTerminal := l.IsTerminal
	if isTerminal == nil {
		isTerminal = term.FileIsTerminal
	}
	if isTerminal(l.In) {
		select {
		case r := <-l.replies:
			return r, nil
		case <-ctx.Done():
			return lineRead{}, cancelled()
		}
	}
	o := stdinread.Options{Prog: l.Prog, Err: l.Err, Clock: l.Clock, GiveUpAfter: stdinread.PipedGiveUp}
	r, err := stdinread.Await(o, l.replies, ctx.Done())
	switch {
	case errors.Is(err, stdinread.ErrStopped):
		return lineRead{}, cancelled()
	case err != nil:
		return lineRead{}, fmt.Errorf("read the answer: %w", err)
	}
	return r, nil
}

// readSecret is readLine with the echo off, put back however the read ends.
func (l *Lines) readSecret(ctx context.Context) (string, error) {
	restore, err := l.EchoOff()
	if err != nil {
		return "", err
	}
	line, err := l.readLine(ctx)
	err = errors.Join(err, restore())
	if err == nil {
		err = l.write("\n")
	}
	return line, err
}

// readLines reads one line of r for each request on want and replies with it, until a read
// fails (the end of input included) or want is closed; then it closes read.
func readLines(r *bufio.Reader, want <-chan struct{}, replies chan<- lineRead, read chan<- struct{}) {
	defer close(read)
	for range want {
		line, err := r.ReadString('\n')
		replies <- lineRead{line: line, err: err}
		if err != nil {
			return
		}
	}
}

func (l *Lines) write(s string) error {
	if _, err := io.WriteString(l.Out, s); err != nil {
		return fmt.Errorf("write the question: %w", err)
	}
	return nil
}
