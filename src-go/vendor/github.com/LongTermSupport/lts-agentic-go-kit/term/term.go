// Package term is the small terminal-output layer for command-line tools: colour only on a
// terminal and never with NO_COLOR, heading and step lines on stderr, the "~" home
// abbreviation, and the exit codes every tool returns.
//
// Output is best effort by design: Printf, Say, PrintError, Step, Answered and Printer.Print do not
// return a failed write (a closed terminal has nobody to tell). The first failure is kept: Term's
// WriteFailed and Finish (the exit code a tool returns) and Printer's Err report it, so a tool that
// must know checks once at the end of its output.
package term

import (
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/shellword"
)

// ExitCode is a tool's exit status. Every run function returns one; only a main turns it
// into the int os.Exit takes.
type ExitCode int

// Exit codes a tool returns. ExitBusy, ExitNoPermission and ExitConfig are the sysexits codes
// (EX_TEMPFAIL, EX_NOPERM, EX_CONFIG); a person's shell does not name them, so Explain says them.
const (
	// ExitOK is success.
	ExitOK ExitCode = 0
	// ExitFailure is any failure with no code of its own.
	ExitFailure ExitCode = 1
	// ExitUsage is a command line the tool could not accept.
	ExitUsage ExitCode = 64
	// ExitBusy is a resource held by another run: trying again later may succeed.
	ExitBusy ExitCode = 75
	// ExitNoPermission is a refusal for lack of permission.
	ExitNoPermission ExitCode = 77
	// ExitConfig is something the tool needs that is not set up on this host.
	ExitConfig ExitCode = 78
	// ExitCancelled is a run the person ended (the 128 plus SIGINT convention).
	ExitCancelled ExitCode = 130
)

// FromChild is the exit code a tool gives for another program that failed with code: a code
// listed above is kept, and any other is a failure (the child's own code means what its
// documentation says, which is not the tool's). It is for a child that failed, so 0, or a
// negative code (killed by a signal), is a failure too.
func FromChild(code int) ExitCode {
	switch c := ExitCode(code); c {
	case ExitUsage, ExitBusy, ExitNoPermission, ExitConfig, ExitCancelled:
		return c
	case ExitOK, ExitFailure:
	}
	return ExitFailure
}

// AsksHelp reports whether args ask for help: a --help or -h before any "--". A command or
// verb answers it with its usage on stdout and ExitOK, before it reads or changes anything, so
// asking for help is never refused and never acts.
func AsksHelp(args []string) bool {
	for _, a := range args {
		switch a {
		case "--":
			return false
		case "--help", "-h":
			return true
		}
	}
	return false
}

// maxExitStatus is the largest status a process can exit with.
const maxExitStatus = 255

// PassThrough is a child's own exit code kept as the tool's, for a command whose spec makes the
// child's code its own (a wrapper that stands in for that program, as a git wrapper does for
// git). Only such commands call it; FromChild is the rule for every other. A value no process can exit with is a failure.
func PassThrough(code int) ExitCode {
	if code < 0 || code > maxExitStatus {
		return ExitFailure
	}
	return ExitCode(code)
}

// Explain is the words for an exit code a person's shell does not name ("exit 78: ..."), empty
// for the codes that need none.
func Explain(code ExitCode) string {
	switch code {
	case ExitBusy:
		return "exit 75: something it needs is held by another run; try again once that has finished"
	case ExitNoPermission:
		return "exit 77: permission was refused"
	case ExitConfig:
		return "exit 78: something it needs is not set up on this host"
	case ExitOK, ExitFailure, ExitUsage, ExitCancelled:
	}
	return ""
}

// Bold and Reset are the escape codes a tool that paints its own table wraps text in.
const (
	Reset  = "\x1b[0m"
	Bold   = "\x1b[1m"
	green  = "\x1b[32m"
	red    = "\x1b[0;31m"
	accent = "\x1b[33m" // terminal index 3: the theme decides its shade
)

// Printer writes to the streams a tool is given and keeps the first write that failed, so a
// tool that printed what nobody could read does not report success: it asks Err when it ends.
type Printer struct {
	err error
}

// Print writes s to w.
func (p *Printer) Print(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil && p.err == nil {
		p.err = err
	}
}

// Err is the first failed Print, nil if every one landed.
func (p *Printer) Err() error { return p.err }

// Term writes a tool's human-facing lines to Err. IsTerminal and Getenv are seams so a
// test decides what is a terminal and what NO_COLOR says.
type Term struct {
	Err        io.Writer
	IsTerminal func(v any) bool
	Getenv     func(key string) string

	// Steps is how many questions this run asks; Step counts up to it.
	Steps int
	step  int

	writeErr error
}

// WriteFailed is the first failed write to Err, nil if every write landed. A tool checks it
// when it ends: output that could not be shown is a failure, not a success.
func (t *Term) WriteFailed() error { return t.writeErr }

// New is a Term on the process's stderr, reading the real environment.
func New() *Term {
	return &Term{Err: os.Stderr, IsTerminal: FileIsTerminal, Getenv: os.Getenv}
}

// devNullPath is the path FileIsTerminal compares a character device with.
var devNullPath = os.DevNull

// FileIsTerminal reports whether v is an *os.File attached to a terminal: a character device
// that is not /dev/null.
func FileIsTerminal(v any) bool {
	f, ok := v.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(devNullPath)
	if err != nil {
		if fsx.Absent(err) {
			return true
		}
		return answersTermios(f)
	}
	return !os.SameFile(info, null)
}

// answersTermios is whether f answers the terminal attributes request, which only a terminal does.
func answersTermios(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

// FileColumns is how many columns wide the terminal v is attached to is: 0 when v is not an
// *os.File on a terminal, or the terminal does not say, which callers take as no limit.
func FileColumns(v any) int {
	f, ok := v.(*os.File)
	if !ok || !FileIsTerminal(f) {
		return 0
	}
	size, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0
	}
	return int(size.Col)
}

// YesNo is a flag's word in the tools' record files: "yes" or "no".
func YesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// ColourOn reports whether w gets colour: only a terminal, and never with NO_COLOR
// (no-color.org), so piped output stays plain text.
func (t *Term) ColourOn(w io.Writer) bool {
	return t.IsTerminal(w) && t.Getenv("NO_COLOR") == ""
}

// Finish is the exit code a tool returns: code, unless the run reported success while its
// output could not be written (to stdout, whose first failure is stdoutErr, or to Err), which
// is a failure. A run that already failed keeps its own, more specific, code.
func (t *Term) Finish(code ExitCode, stdoutErr error) ExitCode {
	if code != ExitOK {
		return code
	}
	if stdoutErr != nil {
		t.PrintError("could not write the output: " + stdoutErr.Error())
		return ExitFailure
	}
	if t.writeErr != nil {
		return ExitFailure
	}
	return code
}

// Printf writes to Err. A failed write to the terminal cannot be reported anywhere
// better, so the first one is kept for the tool to read with WriteFailed when it ends.
func (t *Term) Printf(format string, args ...any) {
	if _, err := fmt.Fprintf(t.Err, format, args...); err != nil && t.writeErr == nil {
		t.writeErr = err
	}
}

// Say is a heading line, bold on a terminal.
func (t *Term) Say(text string) {
	if t.ColourOn(t.Err) {
		text = Bold + text + Reset
	}
	t.Printf("%s\n", text)
}

// PrintError prints the message literally; only the ERROR: label is coloured, and only
// on a terminal.
func (t *Term) PrintError(msg string) {
	label := "ERROR:"
	if t.ColourOn(t.Err) {
		label = red + label + Reset
	}
	t.Printf("%s %s\n", label, msg)
}

// Step is a question's numbered heading, after a blank line.
func (t *Term) Step(title string) {
	t.step++
	t.Printf("\n")
	if t.ColourOn(t.Err) {
		t.Printf("%s%s %d/%d  %s%s\n", Bold, accent, t.step, t.Steps, title, Reset)
		return
	}
	t.Printf("%d/%d  %s\n", t.step, t.Steps, title)
}

// Answered keeps the answer on screen under its step once the prompt has gone.
func (t *Term) Answered(value string) {
	mark := "✓"
	if t.ColourOn(t.Err) {
		mark = green + mark + Reset
	}
	t.Printf("     %s %s\n", mark, value)
}

// ExpandHome is AbbrevHome undone: a path that is "~" or begins "~/" put under home, as a
// shell or ssh's configuration reads it. "~user" forms and an unknown home are left as given.
func ExpandHome(path, home string) string {
	if home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return home + "/" + rest
	}
	return path
}

// HomeWord is path, as AbbrevHome gives it, as one shell word: a leading "~" or "~/" left
// outside the quotes (shellword.Quote) so the shell still expands it to the home.
func HomeWord(path string) string {
	if path == "~" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return "~/" + shellword.Quote(rest)
	}
	return shellword.Quote(path)
}

// AbbrevHome shows a path under home as "~/...".
func AbbrevHome(path, home string) string {
	if home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+"/"); ok {
		return "~/" + rest
	}
	return path
}
