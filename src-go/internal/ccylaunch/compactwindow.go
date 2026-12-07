package ccylaunch

import (
	"bytes"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutpin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/compactwindow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// F27, the auto-compact window of a launch (lts-agentic-ccy issue 119):
// `--compact-window CHECKOUT` prints the environment entry the launcher passes into the
// container, compactwindow's decision for the checkout (the export in the launcher's own
// environment, else the project's autoCompactWindow, which gets no entry, else the ccy default),
// and nothing when there is none to pass. The window in force and where it came from go to
// stderr, with a note when the project's ccy.env or ccy.env.local sets the variable on a line
// that is not a comment: the entrypoint sources those inside the container after this entry, so
// a plain export there wins. Settings read through the checkout's os.Root (checkoutpin C1); one
// that cannot be read, or is not a JSON object, is exit 1 naming it. CHECKOUT is absolute;
// anything else is exit 64. Answered under CCY_LEGACY too: the bash launcher asks it.
const (
	compactWindowFlag  = "--compact-window"
	compactWindowUsage = "usage: claude-yolo " + compactWindowFlag + " CHECKOUT\n"
	ccyEnvRel          = ".claude/ccy/ccy.env"
)

// compactWindow is F27.
func (f Front) compactWindow() term.ExitCode {
	if len(f.Args) != 2 || !filepath.IsAbs(f.Args[1]) {
		return f.usage(compactWindowUsage)
	}
	checkout, err := checkoutpin.RealCheckout(f.Args[1])
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}
	read := func(rel string) ([]byte, bool, error) { return checkoutpin.ReadFile(checkout, rel) }
	window, err := compactwindow.Decide(f.getenv, read)
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}
	line := window.Describe()
	for _, rel := range []string{ccyEnvRel, checkoutpin.EnvLocal} {
		text, _, err := read(rel)
		if err != nil {
			return f.fail("ccy: " + err.Error())
		}
		if setsWindow(text) {
			line += "; " + rel + " sets " + compactwindow.Var + " too, and is sourced inside the container after this, so a plain export there wins"
		}
	}
	var p term.Printer
	p.Print(f.Stderr, line+"\n")
	for _, entry := range window.Env() {
		p.Print(f.Stdout, entry+"\n")
	}
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the window: " + err.Error())
	}
	return term.ExitOK
}

// setsWindow is whether a shell file names the window variable on a line that is not a comment.
func setsWindow(text []byte) bool {
	for line := range bytes.SplitSeq(text, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte("#")) && bytes.Contains(line, []byte(compactwindow.Var)) {
			return true
		}
	}
	return false
}
