// Package hookspath is the detector for the git hooks running in a checkout (Plan 00265 R84,
// issue #427): `core.hooksPath` resolves to the checkout's own scripts/git-hooks, and each hook
// there is executable. A checkout that fails either runs none (or some) of the pre-commit secret
// and private-name scans, the ccy version gates, commit-msg and the pre-push protected-branch
// gate, and git says nothing about it.
//
// H1 core.hooksPath unset is a finding: git then runs .git/hooks, which holds no project hook.
// H2 A relative value is taken from the checkout root, as git takes it; an absolute one is
// resolved through symlinks. Either must name <root>/scripts/git-hooks, or it is a finding.
// H3 Every regular file directly in scripts/git-hooks whose name has no dot is a hook; one with no
// owner execute bit is a finding, because git skips a hook it cannot execute.
// H4 No hook at all, an unreadable hooks directory or a git config read that failed is exit 2:
// the detector would certify nothing.
// H5 Every finding is listed, then the one fix: play-git-hooks-security.yml run on the host
// through CLAUDE/Plan/meta-deploy.bash, never a hand git config (IaC).
//
// qa-changed runs it on every local run with a changed file; the project's session-start
// handler (.claude/hooks/handlers/session_start/hooks_path.py) holds the same judgement.
// Exit 0 the hooks run, 1 a finding, 2 bad usage or the run could not complete.
package hookspath

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootargs"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootpath"
)

// ExitCode is the status qa-hooks-path exits with.
type ExitCode int

// The statuses callers read.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// HooksDir is the tracked hooks directory, from the checkout root.
const HooksDir = "scripts/git-hooks"

// Fix is the one way a finding is put right.
const Fix = "Fix: run playbooks/imports/play-git-hooks-security.yml on the host through ./CLAUDE/Plan/meta-deploy.bash " +
	"(queue it in CLAUDE/Plan/meta-deploy.list); never a hand git config (IaC)."

// Env is everything the command touches outside the repository tree.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	// Cwd is the default root when neither --root nor --scripts is given.
	Cwd string
	// Resolve makes a path free of symlinks.
	Resolve rootpath.Eval
	// Open returns the file system rooted at a directory.
	Open func(root string) fs.FS
	// HooksPath reads core.hooksPath in the checkout: its value, and whether it is set.
	HooksPath func(root string) (string, bool, error)
}

const usageText = `usage: qa-hooks-path [--root DIR] [--scripts DIR]

Whether the repository's git hooks run in this checkout: core.hooksPath must name the checkout's
own scripts/git-hooks, and every hook there must be executable. Otherwise git runs none (or only
some) of the pre-commit scans, commit-msg and pre-push, and says nothing.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text

Exit codes: 0 the hooks run, 1 a finding, 2 bad usage or the run could not complete.
`

// Main runs the command and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, run(args, env, out, errOut), ExitCannotRun)
}

func run(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	parsed, err := rootargs.Strict(args)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		if unknown, isUnknown := errors.AsType[*rootargs.UnknownArgError](err); isUnknown && unknown != nil {
			errOut.Block(usageText)
		}
		return ExitCannotRun
	}
	if parsed.Help {
		out.Block(usageText)
		return ExitOK
	}
	root, err := rootpath.RootVia(env.Resolve, env.Cwd, parsed.Root, parsed.Scripts)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	hooks, findings, err := hookFindings(env.Open(root))
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	value, set, err := env.HooksPath(root)
	if err != nil {
		errOut.Line("ERROR: cannot read core.hooksPath: " + err.Error())
		return ExitCannotRun
	}
	if finding := judgePath(env.Resolve, root, value, set); finding != "" {
		findings = append([]string{finding}, findings...)
	}
	if len(findings) > 0 {
		errOut.Line(fmt.Sprintf("ERROR: %d finding(s): the git hooks do not run in this checkout:", len(findings)))
		for _, f := range findings {
			errOut.Line("  " + f)
		}
		errOut.Line("  " + Fix)
		return ExitFailed
	}
	out.Line(fmt.Sprintf("HOOKS-PATH-OK: core.hooksPath runs %s: %d hook(s), each executable", HooksDir, hooks))
	return ExitOK
}

// judgePath is H1 and H2: the finding for core.hooksPath, or "".
func judgePath(resolve rootpath.Eval, root, value string, set bool) string {
	if !set {
		return "core.hooksPath is not set, so git runs none of " + HooksDir + " (it looks in .git/hooks)"
	}
	want := filepath.Join(root, HooksDir)
	got := value
	if !filepath.IsAbs(got) {
		got = filepath.Join(root, got)
	}
	got = filepath.Clean(got)
	if got == want {
		return ""
	}
	// A path that does not resolve here (another machine's, say) names no hooks git can run here.
	if resolved, err := resolve(got); err == nil && filepath.Clean(resolved) == want {
		return ""
	}
	return fmt.Sprintf("core.hooksPath is %s, which is not this checkout's %s", value, HooksDir)
}

// hookFindings is H3 and H4: how many hooks there are, and each one git would skip.
func hookFindings(fsys fs.FS) (int, []string, error) {
	entries, err := fs.ReadDir(fsys, HooksDir)
	if err != nil {
		return 0, nil, fmt.Errorf("cannot read %s: %w", HooksDir, err)
	}
	var hooks, findings []string
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.Contains(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return 0, nil, fmt.Errorf("cannot stat %s/%s: %w", HooksDir, e.Name(), err)
		}
		hooks = append(hooks, e.Name())
		if info.Mode().Perm()&0o100 == 0 {
			findings = append(findings, path.Join(HooksDir, e.Name())+" is not executable, so git skips it")
		}
	}
	if len(hooks) == 0 {
		return 0, nil, fmt.Errorf("no hook in %s; this detector would certify nothing", HooksDir)
	}
	slices.Sort(findings)
	return len(hooks), findings, nil
}
