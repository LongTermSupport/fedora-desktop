// Package procreadshell is the shell half of the rule proc-read-ends-with-process (CLAUDE/QA.md;
// issue #797): a script that reads a process's file under /proc takes the status that says the
// process has ended. It judges shell files, shell templates, and the scripts plays run and write.
// The judge is qa/internal/procread. The Python half is the judge in qa/sttrules/procread.py.
package procreadshell

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/playscripts"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/procread"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qatrees"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootargs"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootpath"
)

// ExitCode is the status qa-proc-read-shell exits with.
type ExitCode int

// The statuses callers read: 0 clean, 1 a finding or a rule that failed its fixture, 2 the run
// could not complete.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// ruleID is the rule as every finding prints it, and its section of CLAUDE/QA.md.
const ruleID = "proc-read-ends-with-process"

// The rule's fixtures: every line marked "# finding" in the first is one, and the second has none.
const (
	fixtureTree = "tests/fixtures/proc-read-shell/"
	flaggedPath = fixtureTree + "flagged.bash"
	cleanPath   = fixtureTree + "clean.bash"
)

// Env is everything the command touches outside the repository tree.
type Env struct {
	Stdout, Stderr io.Writer
	// Cwd is the default root when neither --root nor --scripts is given.
	Cwd string
	// Resolve makes a root free of symlinks (filepath.EvalSymlinks).
	Resolve rootpath.Eval
	// Open returns the file system rooted at a directory.
	Open func(root string) fs.FS
	// List is the shared discovery's list of that name, as slash paths relative to the root.
	List func(root, name string) ([]string, error)
}

const usageText = `usage: qa-proc-read-shell [--root DIR] [--scripts DIR]

Rule proc-read-ends-with-process, for shell: a command that reads a file under /proc/<pid> fails
once that process has ended, so something must take its status. Judged: shell files, shell
templates (.j2), and the scripts plays run and write. The rule is first proven against its
fixtures in tests/fixtures/proc-read-shell/.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete. stdout is the count line 'passed: N failed: M'; everything else goes to stderr.
`

// Main runs the command and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, run(args, env, out, errOut), ExitCannotRun)
}

func run(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	opts, err := rootargs.Strict(args)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		if unknown, ok := errors.AsType[*rootargs.UnknownArgError](err); ok && unknown != nil {
			errOut.Block(usageText)
		}
		return ExitCannotRun
	}
	if opts.Help {
		out.Block(usageText)
		return ExitOK
	}
	root, err := rootpath.RootVia(env.Resolve, env.Cwd, opts.Root, opts.Scripts)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	fsys := env.Open(root)
	if err := prove(fsys); err != nil {
		errOut.Line("ERROR: " + err.Error())
		if errors.Is(err, errFixture) {
			return ExitFailed
		}
		return ExitCannotRun
	}
	files, err := judge(fsys, func(name string) ([]string, error) { return env.List(root, name) })
	if err == nil && len(files) == 0 {
		err = errors.New("the discovery listed no script; nothing was checked")
	}
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	return report(files, out, errOut)
}

// errFixture is a rule that does not report what its fixture says.
var errFixture = errors.New("the rule failed its fixture")

// prove runs the rule on its fixtures, so a rule that stops matching fails the run.
func prove(fsys fs.FS) error {
	for _, fixture := range []string{flaggedPath, cleanPath} {
		data, err := fs.ReadFile(fsys, fixture)
		if err != nil {
			return fmt.Errorf("cannot read the rule's fixture: %w", err)
		}
		got, err := procread.Findings(string(data))
		if err != nil {
			return fmt.Errorf("%s: %w", fixture, err)
		}
		marks := probeexit.FixtureMarks(string(data))
		if !slices.Equal(marks, got) || fixture == flaggedPath && len(marks) == 0 {
			return fmt.Errorf("%w %s: the fixture marks lines %v, the rule reports %v", errFixture, fixture, marks, got)
		}
	}
	return nil
}

// kind is a kind of file: the discovery's list it is in, which of that list it is, and the lines of
// its findings, with whether it holds a script at all.
type kind struct {
	list  string
	wants func(rel string) bool
	lines func(rel string, data []byte) (found []int, script bool, err error)
}

var kinds = []kind{
	{"shell", func(rel string) bool { return !strings.HasPrefix(rel, fixtureTree) }, inShell},
	{"tracked-files", func(rel string) bool { return path.Ext(rel) == ".j2" }, inTemplate},
	{"yaml", playscripts.IsPlay, inPlay},
}

func inShell(_ string, data []byte) ([]int, bool, error) {
	found, err := procread.Findings(string(data))
	return found, true, err
}

func inTemplate(rel string, data []byte) ([]int, bool, error) {
	if !playscripts.IsShellTemplate(rel, data) {
		return nil, false, nil
	}
	found, err := procread.FindingsInTemplate(string(data))
	return found, true, err
}

func inPlay(_ string, data []byte) ([]int, bool, error) {
	held, err := playscripts.Of(data)
	if err != nil {
		return nil, false, err
	}
	var found []int
	for _, s := range held {
		lines, err := procread.FindingsInTemplate(s.Text)
		if err != nil {
			return nil, false, err
		}
		for _, line := range lines {
			found = append(found, s.LineOf(line))
		}
	}
	return found, len(held) > 0, nil
}

// judged is a file that holds a script, and the lines of its findings.
type judged struct {
	rel   string
	lines []int
}

func judge(fsys fs.FS, list func(name string) ([]string, error)) ([]judged, error) {
	trees, err := qatrees.Load(fsys)
	if err != nil {
		return nil, err
	}
	var files []judged
	for _, k := range kinds {
		rels, err := list(k.list)
		if err != nil {
			return nil, err
		}
		for _, rel := range slices.DeleteFunc(rels, func(rel string) bool { return !k.wants(rel) }) {
			out, err := trees.ExcludesFile(fsys, rel)
			if err != nil {
				return nil, err
			}
			if out {
				continue
			}
			lines, script, err := k.read(fsys, rel)
			if err != nil {
				return nil, err
			}
			if script {
				files = append(files, judged{rel, lines})
			}
		}
	}
	return files, nil
}

func (k kind) read(fsys fs.FS, rel string) (found []int, script bool, err error) {
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return nil, false, fmt.Errorf("cannot read %s: %w", rel, err)
	}
	found, script, err = k.lines(rel, data)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", rel, err)
	}
	return found, script, nil
}

// report prints the findings and the count line.
func report(files []judged, out, errOut *emit.Emitter) ExitCode {
	slices.SortFunc(files, func(a, b judged) int { return strings.Compare(a.rel, b.rel) })
	findings, bad := 0, 0
	for _, f := range files {
		for _, line := range f.lines {
			errOut.Line(fmt.Sprintf("%s:%d: %s", f.rel, line, ruleID))
		}
		findings += len(f.lines)
		if len(f.lines) > 0 {
			bad++
		}
	}
	out.Line(fmt.Sprintf("passed: %d failed: %d", len(files)-bad, bad))
	if findings == 0 {
		return ExitOK
	}
	errOut.Line(fmt.Sprintf("%s: %d finding(s) in %d file(s). Take the read's status as the answer that the process has ended. See CLAUDE/QA.md %q.", ruleID, findings, bad, ruleID))
	return ExitFailed
}
