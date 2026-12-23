package hookspath

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// world is a fake checkout at /repo: its scripts/git-hooks tree, its core.hooksPath and the
// streams of one run.
type world struct {
	mem      fstest.MapFS
	value    string
	set      bool
	readErr  error
	resolved map[string]string
	out, err strings.Builder
}

// hooked is a checkout whose hooks are all executable and whose core.hooksPath is the value the
// play sets.
func hooked() *world {
	return &world{
		mem: fstest.MapFS{
			"scripts/git-hooks/pre-commit":            {Mode: 0o755},
			"scripts/git-hooks/commit-msg":            {Mode: 0o755},
			"scripts/git-hooks/pre-push":              {Mode: 0o700},
			"scripts/git-hooks/README.md":             {Mode: 0o600},
			"scripts/git-hooks/lib/secret-scan.bash":  {Mode: 0o644},
			"scripts/git-hooks/lib":                   {Mode: fs.ModeDir | 0o755},
			"scripts/qa-hooks-path.bash":              {Mode: 0o755},
			"scripts/git-hooks/pre-merge-commit":      {Mode: 0o700},
			"scripts/git-hooks/lib/another-lib.bash":  {Mode: 0o644},
			"scripts/git-hooks/lib/nested/deep.bash":  {Mode: 0o644},
			"scripts/git-hooks/lib/nested":            {Mode: fs.ModeDir | 0o755},
			"scripts/git-hooks/lib/nested/README.txt": {Mode: 0o644},
		},
		value: "scripts/git-hooks",
		set:   true,
	}
}

func (w *world) run(args ...string) ExitCode {
	env := Env{
		Stdout: &w.out,
		Stderr: &w.err,
		Cwd:    "/repo",
		Resolve: func(p string) (string, error) {
			if r, ok := w.resolved[p]; ok {
				return r, nil
			}
			return p, nil
		},
		Open: func(root string) fs.FS {
			if root != "/repo" {
				return fstest.MapFS{}
			}
			return w.mem
		},
		HooksPath: func(root string) (string, bool, error) {
			if root != "/repo" {
				return "", false, errors.New("wrong root " + root)
			}
			return w.value, w.set, w.readErr
		},
	}
	return Main(args, env)
}

func expect(t *testing.T, w *world, want ExitCode, args ...string) {
	t.Helper()
	if got := w.run(args...); got != want {
		t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", got, want, w.out.String(), w.err.String())
	}
}

func contains(t *testing.T, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Fatalf("missing %q in:\n%s", want, text)
	}
}

func TestACheckoutWhoseHooksPathIsTheTrackedHooksPasses(t *testing.T) {
	w := hooked()
	expect(t, w, ExitOK)
	contains(t, w.out.String(), "HOOKS-PATH-OK: core.hooksPath runs scripts/git-hooks: 4 hook(s), each executable")
	if w.err.Len() != 0 {
		t.Fatalf("a pass wrote to stderr: %s", w.err.String())
	}
}

// R84's checkout: no core.hooksPath at any level, so no hook ran and nothing said so.
func TestAnUnsetHooksPathFailsNamingThePlay(t *testing.T) {
	w := hooked()
	w.value, w.set = "", false
	expect(t, w, ExitFailed)
	contains(t, w.err.String(), "core.hooksPath is not set, so git runs none of scripts/git-hooks")
	contains(t, w.err.String(), "play-git-hooks-security.yml")
	contains(t, w.err.String(), "never a hand git config")
	if w.out.Len() != 0 {
		t.Fatalf("a failure wrote a verdict to stdout: %s", w.out.String())
	}
}

// R84's cause: the play set the path on another checkout.
func TestAHooksPathNamingAnotherCheckoutFails(t *testing.T) {
	w := hooked()
	w.value = "/elsewhere/fedora-desktop/scripts/git-hooks"
	expect(t, w, ExitFailed)
	contains(t, w.err.String(), "core.hooksPath is /elsewhere/fedora-desktop/scripts/git-hooks, which is not this checkout's scripts/git-hooks")
}

func TestAnAbsoluteHooksPathThatResolvesHereIsAccepted(t *testing.T) {
	w := hooked()
	w.value = "/link/scripts/git-hooks"
	w.resolved = map[string]string{"/link/scripts/git-hooks": "/repo/scripts/git-hooks"}
	expect(t, w, ExitOK)
}

func TestARelativeHooksPathIsTakenFromTheCheckoutRoot(t *testing.T) {
	w := hooked()
	w.value = "./scripts/../scripts/git-hooks/"
	expect(t, w, ExitOK)
	w = hooked()
	w.value = ".git/hooks"
	expect(t, w, ExitFailed)
	contains(t, w.err.String(), "core.hooksPath is .git/hooks")
}

func TestAHookThatIsNotExecutableFails(t *testing.T) {
	w := hooked()
	w.mem["scripts/git-hooks/pre-push"] = &fstest.MapFile{Mode: 0o644}
	expect(t, w, ExitFailed)
	contains(t, w.err.String(), "scripts/git-hooks/pre-push is not executable, so git skips it")
}

func TestEveryFindingIsListed(t *testing.T) {
	w := hooked()
	w.value, w.set = "", false
	w.mem["scripts/git-hooks/pre-commit"] = &fstest.MapFile{Mode: 0o644}
	expect(t, w, ExitFailed)
	contains(t, w.err.String(), "ERROR: 2 finding(s): the git hooks do not run in this checkout:")
	contains(t, w.err.String(), "not set")
	contains(t, w.err.String(), "pre-commit is not executable")
}

func TestNoHookToJudgeCannotCertify(t *testing.T) {
	w := hooked()
	w.mem = fstest.MapFS{"scripts/git-hooks/README.md": {Mode: 0o600}}
	expect(t, w, ExitCannotRun)
	contains(t, w.err.String(), "no hook in scripts/git-hooks")
}

func TestAMissingHooksDirectoryCannotRun(t *testing.T) {
	w := hooked()
	w.mem = fstest.MapFS{}
	expect(t, w, ExitCannotRun)
	contains(t, w.err.String(), "scripts/git-hooks")
}

func TestAGitConfigReadThatFailsCannotRun(t *testing.T) {
	w := hooked()
	w.readErr = errors.New("git config exited 3")
	expect(t, w, ExitCannotRun)
	contains(t, w.err.String(), "git config exited 3")
}

func TestHelpAndUsage(t *testing.T) {
	w := hooked()
	expect(t, w, ExitOK, "--help")
	contains(t, w.out.String(), "usage: qa-hooks-path")
	w = hooked()
	expect(t, w, ExitCannotRun, "--nope")
	contains(t, w.err.String(), "usage: qa-hooks-path")
}

func TestTheRootComesFromRootOrScripts(t *testing.T) {
	w := hooked()
	expect(t, w, ExitOK, "--scripts", "/repo/scripts")
	w = hooked()
	expect(t, w, ExitOK, "--root", "/repo")
}
