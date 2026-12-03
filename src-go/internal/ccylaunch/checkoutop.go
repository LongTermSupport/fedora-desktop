package ccylaunch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutfile"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// F26, every other checkout file the bash launcher reads, writes or removes (Plan 00266 review
// finding 10): `--checkout-file CHECKOUT VERB REL [ARG]`, each through an os.Root of the checkout
// (internal/checkoutfile C1-C8), so a link a container put at REL, or a directory of it linked out
// of the checkout, is never followed. Semgrep rule ccy-host-checkout-path-by-name keeps the bash
// from naming such a file any other way.
//
//   - read: REL's bytes on stdout; exit 3 when there is no file.
//   - copy-out DIR: REL copied into a new private file of DIR, its path printed; nothing when
//     there is no file.
//   - put SRC: REL replaced by the bytes of the host file SRC.
//   - edit: the person's EDITOR (vi when unset; its words split as the shell splits an unquoted
//     word) run in the terminal's foreground on a copy of REL in a new private directory, the
//     copy written back into REL when the editor exits 0, and the directory removed. A link at
//     REL is refused before any editor runs, and none can be swapped in under the editor.
//   - ensure-line LINE: LINE and a newline added to the end of REL (made when absent) unless a
//     line of REL is LINE already; "present" or "added" printed.
//   - remove: REL removed, a link as the link (absent is no error, a directory is refused).
//   - remove-dir: REL removed when it is an empty directory, else exit 1.
//   - remove-tree: REL and everything under it removed.
//   - count-dirs: the number of directories REL holds (0 when absent).
//   - private-modes: group and other bits cleared under REL, the number changed printed.
//
// CHECKOUT, DIR and SRC are absolute, REL local to the checkout; anything else, or another
// verb, is exit 64. A refusal is exit 1 naming the file. Answered under CCY_LEGACY too.
const (
	checkoutFileFlag  = "--checkout-file"
	checkoutFileUsage = "usage: claude-yolo " + checkoutFileFlag + " CHECKOUT VERB REL [ARG]\n" +
		"  VERB: read | copy-out DIR | put SRC | edit | ensure-line LINE | remove | remove-dir |\n" +
		"        remove-tree | count-dirs | private-modes\n"
	// exitAbsent is read's answer for no file.
	exitAbsent term.ExitCode = 3
)

// checkoutOp is one verb: the ARG it takes, and the act.
type checkoutOp struct {
	arg int // 0 none, 1 any word, 2 an absolute host path
	act func(p *term.Printer, f Front, checkout, rel, arg string) (term.ExitCode, error)
}

var checkoutOps = map[string]checkoutOp{
	"read": {act: func(p *term.Printer, f Front, checkout, rel, _ string) (term.ExitCode, error) {
		content, present, err := checkoutfile.ReadFile(checkout, rel)
		if err != nil || !present {
			return exitAbsent, err
		}
		p.Print(f.Stdout, string(content))
		return term.ExitOK, nil
	}},
	"copy-out": {arg: 2, act: func(p *term.Printer, f Front, checkout, rel, dir string) (term.ExitCode, error) {
		copied, present, err := checkoutfile.CopyOut(checkout, rel, dir)
		if present {
			p.Print(f.Stdout, copied+"\n")
		}
		return term.ExitOK, err
	}},
	"put": {arg: 2, act: func(_ *term.Printer, _ Front, checkout, rel, src string) (term.ExitCode, error) {
		content, err := os.ReadFile(src)
		if err != nil {
			return term.ExitFailure, err
		}
		return term.ExitOK, checkoutfile.WriteFile(checkout, rel, content)
	}},
	"edit": {act: func(_ *term.Printer, f Front, checkout, rel, _ string) (term.ExitCode, error) {
		return term.ExitOK, f.editCheckoutFile(checkout, rel)
	}},
	"ensure-line": {arg: 1, act: func(p *term.Printer, f Front, checkout, rel, line string) (term.ExitCode, error) {
		raw, _, err := checkoutfile.ReadFile(checkout, rel)
		if err != nil {
			return term.ExitFailure, err
		}
		for _, have := range strings.Split(string(raw), "\n") {
			if have == line {
				p.Print(f.Stdout, "present\n")
				return term.ExitOK, nil
			}
		}
		if err := (Front{Dir: checkout}).appendLine(rel, line); err != nil {
			return term.ExitFailure, err
		}
		p.Print(f.Stdout, "added\n")
		return term.ExitOK, nil
	}},
	"remove": {act: func(_ *term.Printer, _ Front, checkout, rel, _ string) (term.ExitCode, error) {
		return term.ExitOK, checkoutfile.RemoveFile(checkout, rel)
	}},
	"remove-dir": {act: func(_ *term.Printer, _ Front, checkout, rel, _ string) (term.ExitCode, error) {
		return term.ExitOK, checkoutfile.RemoveEmptyDir(checkout, rel)
	}},
	"remove-tree": {act: func(_ *term.Printer, _ Front, checkout, rel, _ string) (term.ExitCode, error) {
		return term.ExitOK, checkoutfile.RemoveTree(checkout, rel)
	}},
	"count-dirs": {act: func(p *term.Printer, f Front, checkout, rel, _ string) (term.ExitCode, error) {
		n, err := checkoutfile.CountDirs(checkout, rel)
		return printCount(p, f, n, err)
	}},
	"private-modes": {act: func(p *term.Printer, f Front, checkout, rel, _ string) (term.ExitCode, error) {
		n, err := checkoutfile.PrivateModes(checkout, rel)
		return printCount(p, f, n, err)
	}},
}

// printCount prints n unless err.
func printCount(p *term.Printer, f Front, n int, err error) (term.ExitCode, error) {
	if err == nil {
		p.Print(f.Stdout, strconv.Itoa(n)+"\n")
	}
	return term.ExitOK, err
}

// checkoutFile is F26.
func (f Front) checkoutFile() term.ExitCode {
	if len(f.Args) < 4 || len(f.Args) > 5 || !filepath.IsAbs(f.Args[1]) || !filepath.IsLocal(f.Args[3]) {
		return f.usage(checkoutFileUsage)
	}
	op, known := checkoutOps[f.Args[2]]
	arg := ""
	if len(f.Args) == 5 {
		arg = f.Args[4]
	}
	if !known || (op.arg == 0) != (len(f.Args) == 4) || (op.arg == 2 && !filepath.IsAbs(arg)) {
		return f.usage(checkoutFileUsage)
	}
	checkout, err := checkoutfile.RealCheckout(f.Args[1])
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}
	var p term.Printer
	code, err := op.act(&p, f, checkout, f.Args[3], arg)
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the answer: " + err.Error())
	}
	return code
}

// editCheckoutFile is F26's edit.
func (f Front) editCheckoutFile(checkout, rel string) (err error) {
	dir, err := os.MkdirTemp("", "ccy-edit-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	copied, present, err := checkoutfile.CopyOut(checkout, rel, dir)
	if err != nil {
		return err
	}
	if !present {
		return fmt.Errorf("%s/%s is not there to edit", checkout, rel)
	}
	words := strings.Fields(f.getenv("EDITOR"))
	if len(words) == 0 {
		words = []string{"vi"}
	}
	runner := f.Foreground
	if runner == nil {
		runner = execx.OS{}
	}
	exit, err := runner.Foreground(execx.Cmd{Name: words[0], Args: append(words[1:], copied)})
	if err != nil {
		return err
	}
	if exit.Code != 0 || exit.Signal != 0 {
		return fmt.Errorf("%s did not exit 0, so %s/%s is left as it was", words[0], checkout, rel)
	}
	content, err := os.ReadFile(copied)
	if err != nil {
		return err
	}
	return checkoutfile.WriteFile(checkout, rel, content)
}
