package ansible

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootargs"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootpath"
)

// ExitCode is the status qa-ansible exits with.
type ExitCode int

// The statuses callers read: 0 no violation, 1 at least one, 2 the run could not complete.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// defaultReportPath is where the machine report goes unless QA_JSON_OUT says otherwise.
const defaultReportPath = "/tmp/qa-ansible-results.json"

// SearchDirs are the Ansible source trees, in the order they are searched. roles/ is an
// ansible-galaxy install target and is legitimately absent on a clean checkout.
var SearchDirs = []string{"playbooks", tasksKey, "vars", "environment", "roles"}

// Env is everything the command touches outside the repository tree: the environment, the two
// streams, the working directory, how a root directory is opened and how the report is written.
type Env struct {
	Getenv func(string) string
	Stdout io.Writer
	Stderr io.Writer
	// Cwd is the default root when neither --root nor --scripts is given.
	Cwd string
	// Open returns the file system rooted at a directory.
	Open func(root string) fs.FS
	// Ignored lists the gitignored files under the scanned directories of a root, as slash paths
	// relative to it. They are not part of what the gate judges (E6a).
	Ignored func(root string) ([]string, error)
	// WriteFile writes the report.
	WriteFile func(path string, data []byte) error
}

// usageText is --help: the options, then every check from the catalogue, so the help cannot
// leave one out.
var usageText = usageHead + checkHelp() + usageTail

const usageHead = `usage: qa-ansible [--root DIR] [--scripts DIR]

Static Ansible QA over playbooks/ tasks/ vars/ environment/ roles/. The checks, by the ID each
reports its findings under, and what each reports:

`

const usageTail = `
  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text

QA_JSON_OUT       where the machine report goes (default /tmp/qa-ansible-results.json).

Exit codes: 0 no violation, 1 a violation, 2 bad usage or the run could not complete.
stdout is the violations and the summary; failure to run goes to stderr.
`

// options is the parsed command line.
type options struct {
	help    bool
	root    string
	scripts string
}

// parseArgs reads the command line. The bash ignored every argument, so a typo ran the scan;
// here anything unknown is a usage error.
func parseArgs(args []string) (options, error) {
	parsed, err := rootargs.Strict(args)
	return options{help: parsed.Help, root: parsed.Root, scripts: parsed.Scripts}, err
}

// reportPath is where the machine report is written.
func reportPath(getenv func(string) string) string {
	if path := getenv("QA_JSON_OUT"); path != "" {
		return path
	}
	return defaultReportPath
}

// Main runs the command and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, run(args, env, out, errOut), ExitCannotRun)
}

func run(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	opts, err := parseArgs(args)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		if unknown, isUnknown := errors.AsType[*rootargs.UnknownArgError](err); isUnknown && unknown != nil {
			errOut.Text(usageText)
		}
		return ExitCannotRun
	}
	if opts.help {
		out.Text(usageText)
		return ExitOK
	}
	root, err := rootpath.Root(env.Cwd, opts.root, opts.scripts)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	ignored, err := env.Ignored(root)
	if err != nil {
		errOut.Line("ERROR: cannot list the gitignored files under " + root + ": " + err.Error())
		return ExitCannotRun
	}
	findings, err := Scan(published(env.Open(root), ignored), root)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	return finish(findings, reportPath(env.Getenv), env.WriteFile, out, errOut)
}

// finish prints the violations, writes the report and prints the summary.
func finish(findings Findings, path string, write func(string, []byte) error, out, errOut *emit.Emitter) ExitCode {
	for _, line := range findings.Out {
		out.Line(line)
	}
	body, err := findings.JSON()
	if err == nil {
		err = write(path, body)
	}
	if err != nil {
		errOut.Line(fmt.Sprintf("ERROR: cannot write the report %s: %v", path, err))
		return ExitCannotRun
	}
	for _, line := range findings.Summary(path) {
		out.Line(line)
	}
	if findings.Errors() > 0 {
		return ExitFailed
	}
	return ExitOK
}

// Scan runs the checks of checkCatalogue over the tree and returns what they found. An error is a run that
// could not complete: no search directory, no playbooks directory, a file that cannot be read.
func Scan(fsys fs.FS, root string) (Findings, error) {
	var dirs []string
	for _, dir := range SearchDirs {
		found, err := dirExists(fsys, dir)
		if err != nil {
			return Findings{}, err
		}
		if found {
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) == 0 {
		return Findings{}, fmt.Errorf("none of the expected Ansible dirs (playbooks/ tasks/ vars/ environment/ roles/) exist under %s", root)
	}
	hasPlaybooks, err := dirExists(fsys, "playbooks")
	if err != nil {
		return Findings{}, err
	}
	if !hasPlaybooks {
		return Findings{}, fmt.Errorf("%s/playbooks does not exist; the hygiene and scope checks have nothing to read", root)
	}
	var f Findings
	if err := scanPatterns(fsys, root, dirs, &f); err != nil {
		return Findings{}, err
	}
	return f, nil
}

// scanPatterns runs the checks in the order the bash did, appending each finding's stdout line.
func scanPatterns(fsys fs.FS, root string, dirs []string, f *Findings) error {
	hits, err := grepLines(fsys, dirs, failFastPattern.MatchString)
	if err != nil {
		return err
	}
	for _, v := range failFastViolations(hits) {
		f.Out = append(f.Out, errorLine(ruleFailFast, v))
		f.FailFast = append(f.FailFast, v)
	}
	playbooks, err := loadPlaybooks(fsys)
	if err != nil {
		return err
	}
	if len(playbooks) == 0 {
		return errors.New("no playbook (a file with a '- hosts:' line) found under playbooks/; the hygiene and scope checks have nothing to read")
	}
	f.Playbooks = len(playbooks)
	hy := hygiene(playbooks)
	f.Out, f.Hygiene = append(f.Out, hy.out...), hy.entries
	selfHits, err := grepLines(fsys, dirs, selfDefaultMatch)
	if err != nil {
		return err
	}
	for _, h := range selfHits {
		v := h.String()
		f.Out = append(f.Out, errorLine(ruleSelfRef, v))
		f.SelfRef = append(f.SelfRef, v)
	}
	sc := scope(playbooks, root)
	f.Out, f.Scope = append(f.Out, sc.out...), sc.entries
	au := audience(playbooks, root)
	f.Out, f.Audience = append(f.Out, au.out...), au.entries
	if err := scanFacts(fsys, dirs, f); err != nil {
		return err
	}
	if err := scanRegexBackrefs(fsys, dirs, f); err != nil {
		return err
	}
	if err := scanRegexEscapes(fsys, dirs, f); err != nil {
		return err
	}
	if err := scanRootUmask(fsys, dirs, f); err != nil {
		return err
	}
	if err := scanPlayUX(fsys, dirs, f); err != nil {
		return err
	}
	return scanSudoers(fsys, dirs, f)
}

// scanFacts runs the deprecated fact variable check, then the guessed uid check.
func scanFacts(fsys fs.FS, dirs []string, f *Findings) error {
	facts, err := uncommentedHits(fsys, dirs, factVarMatch)
	if err != nil {
		return err
	}
	for _, v := range facts {
		f.Out = append(f.Out, errorLine(ruleFactVar, v), "    Use ansible_facts['<name>'] — top-level injection is removed in ansible-core 2.24.")
		f.FactVars = append(f.FactVars, v)
	}
	uids, err := uncommentedHits(fsys, dirs, runtimeDirMatch)
	if err != nil {
		return err
	}
	for _, v := range uids {
		f.Out = append(f.Out, errorLine(ruleGuessedUID, v), "    Resolve it: ansible.builtin.getent + ansible_facts['getent_passwd'][user_login][1].")
		f.GuessedUID = append(f.GuessedUID, v)
	}
	return nil
}

// uncommentedHits is each line under dirs that match accepts and that is not a comment line.
func uncommentedHits(fsys fs.FS, dirs []string, match func(string) bool) ([]string, error) {
	hits, err := grepLines(fsys, dirs, match)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, h := range hits {
		if !commentOnly(h.text) {
			out = append(out, h.String())
		}
	}
	return out, nil
}
