package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const allowedHosts = ".claude/ccy/allowed-hostnames"

// F26: read prints a checkout file's bytes, exit 3 when there is none; a link at it is refused.
func TestCheckoutFileRead(t *testing.T) {
	r := filesRun(t, checkoutFileFlag, "CHECKOUT", "read", allowedHosts)
	r.answered(t, exitAbsent)
	if r.stdout.Len() != 0 {
		t.Fatalf("absent printed %q", r.stdout)
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "read", allowedHosts)
	r.write(t, allowedHosts, "never\n")
	r.answered(t, term.ExitOK)
	if r.stdout.String() != "never\n" {
		t.Fatalf("read %q", r.stdout)
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "read", allowedHosts)
	r.link(t, allowedHosts, hostFile(t))
	r.refused(t, allowedHosts)
}

// F26: copy-out prints the private copy's path, nothing when absent; put writes a host file's
// bytes into the checkout and never through a link; append-line adds a line.
func TestCheckoutFileCopyOutPutAppend(t *testing.T) {
	into := t.TempDir()
	r := filesRun(t, checkoutFileFlag, "CHECKOUT", "copy-out", ".claude/ccy/Dockerfile", into)
	r.answered(t, term.ExitOK)
	if r.stdout.Len() != 0 {
		t.Fatalf("absent printed %q", r.stdout)
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "copy-out", ".claude/ccy/Dockerfile", into)
	r.write(t, ".claude/ccy/Dockerfile", "FROM x\n")
	r.answered(t, term.ExitOK)
	copied := strings.TrimSuffix(r.stdout.String(), "\n")
	if raw, err := os.ReadFile(copied); err != nil || string(raw) != "FROM x\n" || filepath.Dir(copied) != into {
		t.Fatalf("copy %q: %q %v", copied, raw, err)
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "put", ".claude/ccy/Dockerfile", copied)
	r.answered(t, term.ExitOK)
	if r.read(t, ".claude/ccy/Dockerfile") != "FROM x\n" {
		t.Fatal("put did not write the file")
	}
	host := hostFile(t)
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "put", ".claude/ccy/Dockerfile", copied)
	r.link(t, ".claude/ccy/Dockerfile", host)
	r.refused(t, ".claude/ccy/Dockerfile")
	keptHost(t, host)
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "ensure-line", allowedHosts, "never")
	r.write(t, allowedHosts, "a-host\n")
	r.answered(t, term.ExitOK)
	if r.read(t, allowedHosts) != "a-host\nnever\n" || r.stdout.String() != "added\n" {
		t.Fatalf("appended %q, said %q", r.read(t, allowedHosts), r.stdout)
	}
	dir := r.front.Dir
	r = newRun(install(t), checkoutFileFlag, dir, "ensure-line", allowedHosts, "never")
	r.answered(t, term.ExitOK)
	if r.stdout.String() != "present\n" {
		t.Fatalf("a line already there: %q", r.stdout)
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "ensure-line", allowedHosts, "never")
	r.answered(t, term.ExitOK)
	if r.read(t, allowedHosts) != "never\n" {
		t.Fatalf("made %q", r.read(t, allowedHosts))
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "ensure-line", allowedHosts, "never")
	r.link(t, allowedHosts, host)
	r.refused(t, allowedHosts)
	keptHost(t, host)
}

// F26: remove, remove-dir and remove-tree act on the names, never on what a link names;
// count-dirs counts directories; private-modes prints how many it changed.
func TestCheckoutFileRemoveCountModes(t *testing.T) {
	host := hostFile(t)
	r := filesRun(t, checkoutFileFlag, "CHECKOUT", "remove", ".claude/ccy/state/r.json")
	r.link(t, ".claude/ccy/state/r.json", host)
	r.answered(t, term.ExitOK)
	keptHost(t, host)
	if _, err := os.Lstat(r.at(".claude/ccy/state/r.json")); !os.IsNotExist(err) {
		t.Fatalf("the link was not removed: %v", err)
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "count-dirs", ".claude/ccy/sessions")
	r.write(t, ".claude/ccy/sessions/a/f", "x")
	r.write(t, ".claude/ccy/sessions/b/f", "x")
	r.answered(t, term.ExitOK)
	if r.stdout.String() != "2\n" {
		t.Fatalf("counted %q", r.stdout)
	}
	dir := r.front.Dir
	r = newRun(install(t), checkoutFileFlag, dir, "remove-dir", ".claude/ccy")
	r.answered(t, term.ExitFailure)
	if !strings.Contains(r.stderr.String(), dir+"/.claude/ccy") {
		t.Fatalf("a directory with entries: %q", r.stderr)
	}
	r = newRun(install(t), checkoutFileFlag, dir, "remove-tree", ".claude/ccy/sessions")
	r.answered(t, term.ExitOK)
	r = newRun(install(t), checkoutFileFlag, dir, "remove-dir", ".claude/ccy")
	r.answered(t, term.ExitOK)
	if _, err := os.Lstat(filepath.Join(dir, ".claude/ccy")); !os.IsNotExist(err) {
		t.Fatalf("the empty directory was kept: %v", err)
	}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "private-modes", ".claude")
	r.write(t, ".claude/x", "x")
	if err := os.Chmod(r.at(".claude/x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.answered(t, term.ExitOK)
	if r.stdout.String() != "1\n" {
		t.Fatalf("changed %q", r.stdout)
	}
}

// editor is a Foregrounder that edits the file its command names, as a person would.
type editor struct {
	cmds []execx.Cmd
	add  string
	code int
}

func (e *editor) Foreground(c execx.Cmd) (execx.Exit, error) {
	e.cmds = append(e.cmds, c)
	path := c.Args[len(c.Args)-1]
	raw, err := os.ReadFile(path)
	if err != nil {
		return execx.Exit{}, err
	}
	return execx.Exit{Code: e.code}, os.WriteFile(path, append(raw, e.add...), 0o600)
}

// F26: edit runs EDITOR (vi when unset, its words split) on a private copy outside the checkout,
// writes the copy back through the os.Root and removes it; an editor that fails leaves the file
// as it was, and a link at it is refused before any editor runs.
func TestCheckoutFileEdit(t *testing.T) {
	ed := &editor{add: "RUN true\n"}
	r := filesRun(t, checkoutFileFlag, "CHECKOUT", "edit", ".claude/ccy/Dockerfile")
	r.front.Foreground = ed
	r.write(t, ".claude/ccy/Dockerfile", "FROM x\n")
	r.env("EDITOR=code -w")
	r.answered(t, term.ExitOK)
	if r.read(t, ".claude/ccy/Dockerfile") != "FROM x\nRUN true\n" {
		t.Fatalf("edited %q", r.read(t, ".claude/ccy/Dockerfile"))
	}
	copied := ed.cmds[0].Args[1]
	if ed.cmds[0].Name != "code" || ed.cmds[0].Args[0] != "-w" || strings.HasPrefix(copied, r.front.Dir) {
		t.Fatalf("ran %+v", ed.cmds[0])
	}
	if _, err := os.Stat(filepath.Dir(copied)); !os.IsNotExist(err) {
		t.Fatalf("the private copy was left: %v", err)
	}
	ed = &editor{add: "RUN false\n", code: 1}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "edit", ".claude/ccy/Dockerfile")
	r.front.Foreground = ed
	r.write(t, ".claude/ccy/Dockerfile", "FROM x\n")
	r.answered(t, term.ExitFailure)
	if r.read(t, ".claude/ccy/Dockerfile") != "FROM x\n" || ed.cmds[0].Name != "vi" {
		t.Fatalf("a failed edit was written back, or vi was not the default: %q %+v", r.read(t, ".claude/ccy/Dockerfile"), ed.cmds)
	}
	host := hostFile(t)
	ed = &editor{}
	r = filesRun(t, checkoutFileFlag, "CHECKOUT", "edit", ".claude/ccy/Dockerfile")
	r.front.Foreground = ed
	r.link(t, ".claude/ccy/Dockerfile", host)
	r.refused(t, ".claude/ccy/Dockerfile")
	keptHost(t, host)
	if len(ed.cmds) != 0 {
		t.Fatal("an editor ran on a planted link")
	}
}

// F26: a wrong verb, a missing or extra argument, a relative CHECKOUT, an absolute or escaping
// REL, or a relative host path is exit 64.
func TestCheckoutFileUsage(t *testing.T) {
	for _, args := range [][]string{
		{checkoutFileFlag},
		{checkoutFileFlag, "CHECKOUT", "read"},
		{checkoutFileFlag, "CHECKOUT", "write", allowedHosts},
		{checkoutFileFlag, "CHECKOUT", "read", allowedHosts, "extra"},
		{checkoutFileFlag, "relative", "read", allowedHosts},
		{checkoutFileFlag, "CHECKOUT", "read", "/etc/passwd"},
		{checkoutFileFlag, "CHECKOUT", "read", "../outside"},
		{checkoutFileFlag, "CHECKOUT", "put", allowedHosts, "relative"},
		{checkoutFileFlag, "CHECKOUT", "copy-out", allowedHosts},
	} {
		r := filesRun(t, args...)
		r.answered(t, term.ExitUsage)
	}
}
