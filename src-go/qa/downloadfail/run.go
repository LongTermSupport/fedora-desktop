// Package downloadfail is the gate for the rule download-without-fail (CLAUDE/QA.md; issue #798): a
// curl whose output is run or installed is told to fail on an HTTP error. It judges shell files,
// shell templates, the scripts plays run and write, Dockerfiles, and the shell blocks of documents,
// which people copy. The judge is qa/internal/fetchfail.
package downloadfail

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/fetchfail"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/probeexit"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootargs"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootpath"
)

// ExitCode is the status qa-download-fail exits with.
type ExitCode int

// The statuses callers read: 0 clean, 1 a finding or a rule that failed its fixture, 2 the run
// could not complete.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// ruleID is the rule as every finding prints it, and its section of CLAUDE/QA.md.
const ruleID = "download-without-fail"

// The rule's fixtures: every line marked "# finding" in the first is one, and the second has none.
const (
	fixtureTree = "tests/fixtures/download-without-fail/"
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

const usageText = `usage: qa-download-fail [--root DIR] [--scripts DIR]

Rule download-without-fail: a curl whose output is run or installed must carry --fail (-f).
--fail-with-body does not do: it writes the error page. Judged: shell files, shell
templates (.j2), the scripts plays run and write, Dockerfiles, and the bash, sh, shell and
dockerfile blocks of Markdown files. The rule is first proven against its fixtures in
tests/fixtures/download-without-fail/.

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
	texts, files, err := read(fsys, func(name string) ([]string, error) { return env.List(root, name) })
	if err == nil && files == 0 {
		err = errors.New("the discovery listed no script; nothing was checked")
	}
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	return judge(texts, files, out, errOut)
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
		found, err := fetchfail.Findings(string(data))
		if err != nil {
			return fmt.Errorf("%s: %w", fixture, err)
		}
		var got []int
		for _, f := range found {
			got = append(got, f.Line)
		}
		marks := probeexit.FixtureMarks(string(data))
		if !slices.Equal(marks, got) || fixture == flaggedPath && len(marks) == 0 {
			return fmt.Errorf("%w %s: the fixture marks lines %v, the rule reports %v", errFixture, fixture, marks, got)
		}
	}
	return nil
}

// judge reports on every text: the findings, the blocks nobody could judge, and the count line. A
// block that names curl and cannot be read is no pass: the run could not complete.
func judge(texts []script, files int, out, errOut *emit.Emitter) ExitCode {
	var lines []string
	bad := map[string]bool{}
	unread := 0
	for _, s := range texts {
		findings := fetchfail.Findings
		if s.jinja {
			findings = fetchfail.FindingsInTemplate
		}
		found, err := findings(s.text)
		switch {
		case err != nil && s.excerpt && !strings.Contains(s.text, "curl"):
			continue
		case err != nil && s.excerpt:
			errOut.Line(fmt.Sprintf("ERROR: %s:%d: this block names curl and cannot be read as bash: %v", s.path, s.lineOf(1), err))
			unread++
		case err != nil:
			errOut.Line(fmt.Sprintf("ERROR: %s:%d: %v", s.path, s.lineOf(1), err))
			return ExitCannotRun
		}
		for _, f := range found {
			lines = append(lines, fmt.Sprintf("%s:%d: %s (%s)", s.path, s.lineOf(f.Line), ruleID, f.Use))
			bad[s.path] = true
		}
	}
	slices.Sort(lines)
	for _, line := range lines {
		errOut.Line(line)
	}
	out.Line(fmt.Sprintf("passed: %d failed: %d", files-len(bad), len(bad)))
	if len(lines) > 0 {
		errOut.Line(fmt.Sprintf("%s: %d finding(s) in %d file(s). Add --fail (-f) to the curl. See CLAUDE/QA.md %q.", ruleID, len(lines), len(bad), ruleID))
	}
	switch {
	case unread > 0:
		errOut.Line(fmt.Sprintf("%d block(s) not judged: write them as bash, or mark them as another language", unread))
		return ExitCannotRun
	case len(lines) > 0:
		return ExitFailed
	}
	return ExitOK
}
