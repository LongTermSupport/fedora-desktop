package extractedtrees

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootpath"
)

// ExitCode is the status qa-extracted-trees exits with.
type ExitCode int

// The statuses callers read.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// BaseVariable names the commit the change is taken from when no --base is given: the variable
// CI sets for the bash-limits ratchet, a point the change has not reached (.github/workflows/qa.yml).
const BaseVariable = "QA_BASH_LIMITS_BASE"

// Env is everything the command touches outside its own logic.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	// Cwd is the root when neither --root nor --scripts is given.
	Cwd string
	// Resolve makes a path free of symlinks.
	Resolve  rootpath.Eval
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	// Git runs git in root and returns its stdout; a non-zero exit is an error.
	Git func(ctx context.Context, root string, args ...string) (string, error)
}

const usageText = `usage: qa-extracted-trees [--root DIR | --scripts DIR] [--base REF | --files FILE...]

The freeze gate for trees moved out of this repository (Plan 00270): a change that adds or
modifies a file under a tree listed in src-go/extracted-trees.tsv fails, naming the repository
the tree now lives in. Deleting a file under a listed tree is allowed, and so is a change to one
that only removes lines (git's numstat: none added, some removed; the owner's Q118), so code a
deletion leaves unused can go. An added file, an added line or a binary change still fails.

  (no flags)      the change from where HEAD split from $QA_BASH_LIMITS_BASE, else from
                  origin's default branch, to the work tree, plus untracked files
  --base REF      the change from where HEAD split from REF to the work tree, plus untracked
                  files (a REF that moved on since is not diffed against itself)
  --files FILE... judge exactly these repository-relative files (no git), each as a change
                  that adds lines: a name alone cannot show a removal
  --root DIR      the repository root (default: the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text

Exit codes: 0 nothing frozen touched, 1 a finding, 2 bad usage or the run could not complete.
`

type options struct {
	root, scripts, base string
	files               []string
	listed              bool
	help                bool
}

func parseArgs(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-h", "--help":
			o.help = true
		case "--root", "--scripts", "--base":
			if i+1 >= len(args) || args[i+1] == "" {
				return o, fmt.Errorf("%s needs a value", a)
			}
			i++
			switch a {
			case "--root":
				o.root = args[i]
			case "--scripts":
				o.scripts = args[i]
			default:
				o.base = args[i]
			}
		case "--files":
			o.listed, o.files = true, args[i+1:]
			i = len(args)
		default:
			return o, fmt.Errorf("unknown argument %q", a)
		}
	}
	if o.listed && len(o.files) == 0 {
		return o, errors.New("--files needs at least one file")
	}
	if o.listed && o.base != "" {
		return o, errors.New("--base and --files cannot be used together")
	}
	if o.root != "" && o.scripts != "" {
		return o, errors.New("--root and --scripts cannot be used together")
	}
	return o, nil
}

// Main runs the command and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, run(args, env, out, errOut), ExitCannotRun)
}

func run(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	o, err := parseArgs(args)
	if err != nil {
		errOut.Line("ERROR: qa-extracted-trees: " + err.Error())
		errOut.Block(usageText)
		return ExitCannotRun
	}
	if o.help {
		out.Block(usageText)
		return ExitOK
	}
	root, err := rootpath.RootVia(env.Resolve, env.Cwd, o.root, o.scripts)
	if err != nil {
		errOut.Line("ERROR: qa-extracted-trees: " + err.Error())
		return ExitCannotRun
	}
	body, err := env.ReadFile(filepath.Join(root, TablePath))
	if err != nil {
		errOut.Line(fmt.Sprintf("ERROR: qa-extracted-trees: cannot read %s: %v", TablePath, err))
		return ExitCannotRun
	}
	rows, err := Parse(string(body))
	if err != nil {
		errOut.Line("ERROR: qa-extracted-trees: " + err.Error())
		return ExitCannotRun
	}
	files := o.files
	var removals []string
	if !o.listed {
		if len(rows) == 0 {
			out.Line("EXTRACTED-TREES-OK: no tree is listed in " + TablePath + ", so nothing is frozen")
			return ExitOK
		}
		if files, removals, err = changedFiles(context.Background(), env, root, o.base); err != nil {
			errOut.Line("ERROR: qa-extracted-trees: " + err.Error())
			return ExitCannotRun
		}
	}
	findings := Touched(rows, files)
	if len(findings) > 0 {
		for _, f := range findings {
			errOut.Line("✗ " + f.Message())
		}
		errOut.Line(fmt.Sprintf("✗ qa-extracted-trees: %d changed file(s) under an extracted tree; the tree is frozen here once it lives in its own repository", len(findings)))
		return ExitFailed
	}
	out.Line(fmt.Sprintf("EXTRACTED-TREES-OK: %d changed file(s) judged against %d extracted tree(s), none touched; %d only remove lines under a frozen tree",
		len(files)+len(removals), len(rows), len(Touched(rows, removals))))
	return ExitOK
}

// changedFiles is every file added or modified from the base to the work tree, plus the
// untracked files a commit of the work tree would carry. Deletions are left out: removing a
// frozen tree is allowed. A file whose change only removes lines (git's numstat: none added,
// some removed) is returned apart, as a removal: the owner allowed those under a frozen tree
// (Q118), so code a deletion leaves unused can go. Every other change, a binary one included,
// is a changed file.
func changedFiles(ctx context.Context, env Env, root, base string) (changed, removals []string, err error) {
	if base == "" {
		if base, err = defaultBase(ctx, env, root); err != nil {
			return nil, nil, err
		}
	}
	// From where HEAD split from the base (issue 675): diffed against a base that moved on since,
	// the base's own new changes would be judged, reversed, as this branch's.
	fork, err := env.Git(ctx, root, "merge-base", "HEAD", base)
	if err != nil {
		return nil, nil, fmt.Errorf("where HEAD split from %s (a bad ref, or one sharing no commit with HEAD): %w", base, err)
	}
	base = strings.TrimSpace(fork)
	diff, err := env.Git(ctx, root, "diff", "--numstat", "--no-renames", "--diff-filter=d", "-z", base, "--")
	if err != nil {
		return nil, nil, fmt.Errorf("the change from %s: %w", base, err)
	}
	for _, rec := range splitZ(diff) {
		file, removalOnly, perr := parseNumstat(rec)
		if perr != nil {
			return nil, nil, fmt.Errorf("the change from %s: %w", base, perr)
		}
		if removalOnly {
			removals = append(removals, file)
		} else {
			changed = append(changed, file)
		}
	}
	untracked, err := env.Git(ctx, root, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, nil, fmt.Errorf("the untracked files: %w", err)
	}
	return append(changed, splitZ(untracked)...), removals, nil
}

// parseNumstat reads one record of `git diff --numstat -z` with renames off: lines added, a tab,
// lines removed, a tab, the path; a binary file is "-" for both counts. It says whether the change
// only removes lines. A record in any other shape is an error, never a guess.
func parseNumstat(rec string) (file string, removalOnly bool, err error) {
	cols := strings.SplitN(rec, "\t", 3)
	if len(cols) != 3 || cols[2] == "" {
		return "", false, fmt.Errorf("unreadable numstat record %q", rec)
	}
	added, removed, file := cols[0], cols[1], cols[2]
	if added == "-" && removed == "-" {
		return file, false, nil
	}
	a, aerr := strconv.ParseUint(added, 10, 64)
	r, rerr := strconv.ParseUint(removed, 10, 64)
	if aerr != nil || rerr != nil {
		return "", false, fmt.Errorf("unreadable numstat record %q", rec)
	}
	return file, a == 0 && r > 0, nil
}

func defaultBase(ctx context.Context, env Env, root string) (string, error) {
	if set := strings.TrimSpace(env.Getenv(BaseVariable)); set != "" {
		return set, nil
	}
	head, err := env.Git(ctx, root, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	if err != nil {
		return "", fmt.Errorf("no base to take the change from: origin's default branch is not known here (run: git remote set-head origin --auto, or set %s, or pass --base): %w", BaseVariable, err)
	}
	base, err := env.Git(ctx, root, "merge-base", "HEAD", strings.TrimSpace(head))
	if err != nil {
		return "", fmt.Errorf("no base to take the change from: %w", err)
	}
	return strings.TrimSpace(base), nil
}

func splitZ(text string) []string {
	var out []string
	for f := range strings.SplitSeq(text, "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}
