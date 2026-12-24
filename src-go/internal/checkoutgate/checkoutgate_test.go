package checkoutgate_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutgate"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const checkout = "/home/u/Projects/fedora-desktop"

// world is the checkout as git would describe it; each field is one answer.
type world struct {
	status      string // porcelain v1 -z
	detached    bool
	noUpstream  bool
	fetchFails  bool
	upstreamErr bool
	ahead       int
	behind      int
	brokenGit   string // the argv prefix (after git) that fails as a fault
	top         string // the work tree's top level; empty is checkout
}

func (w world) fake() *execx.Fake {
	f := &execx.Fake{}
	f.On([]string{"git", "rev-parse", "--show-toplevel"}, execx.Result{Stdout: []byte(cmp.Or(w.top, checkout) + "\n")})
	f.On([]string{"git", "status"}, execx.Result{Stdout: []byte(w.status)})
	if w.detached {
		f.On([]string{"git", "symbolic-ref"}, execx.Result{ExitCode: 1})
	} else {
		f.On([]string{"git", "symbolic-ref"}, execx.Result{Stdout: []byte("F44\n")})
	}
	f.On([]string{"git", "rev-parse", "--verify", "HEAD"}, execx.Result{Stdout: []byte("0123456789abcdef0123456789abcdef01234567\n")})
	if w.noUpstream {
		f.On([]string{"git", "config"}, execx.Result{ExitCode: 1})
	} else {
		f.On([]string{"git", "config"}, execx.Result{Stdout: []byte("refs/heads/F44\n")})
	}
	f.On([]string{"git", "config", "--list"}, execx.Result{})
	if w.fetchFails {
		f.On([]string{"git", "fetch"}, execx.Result{ExitCode: 128, Stderr: []byte("fatal: Could not resolve host: github.com")})
	} else {
		f.On([]string{"git", "fetch"}, execx.Result{})
	}
	if w.upstreamErr {
		f.On([]string{"git", "rev-parse", "--abbrev-ref"},
			execx.Result{ExitCode: 128, Stderr: []byte("fatal: no such branch: 'gone'")})
	} else {
		f.On([]string{"git", "rev-parse", "--abbrev-ref"}, execx.Result{Stdout: []byte("origin/F44\n")})
	}
	f.On([]string{"git", "rev-list"}, execx.Result{Stdout: fmtCounts(w.ahead, w.behind)})
	if w.brokenGit != "" {
		f.On(append([]string{"git"}, strings.Fields(w.brokenGit)...), execx.Result{ExitCode: 128, Stderr: []byte("fatal: broken")})
	}
	return f
}

func fmtCounts(a, b int) []byte {
	return []byte(strconv.Itoa(a) + "\t" + strconv.Itoa(b) + "\n")
}

type result struct {
	code   term.ExitCode
	stderr string
	git    *execx.Fake
}

func run(t *testing.T, w world, args ...string) result {
	t.Helper()
	f := w.fake()
	var errOut bytes.Buffer
	code := checkoutgate.App{Git: gitx.New(f), Stderr: &errOut}.Run(context.Background(), args)
	return result{code: code, stderr: errOut.String(), git: f}
}

func (r result) says(t *testing.T, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(r.stderr, p) {
			t.Fatalf("stderr lacks %q:\n%s", p, r.stderr)
		}
	}
}

// G1: clean and level after a fetch passes, naming the upstream on stderr.
func TestG1CleanAndLevelPasses(t *testing.T) {
	r := run(t, world{}, checkout, "--changed")
	if r.code != term.ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	r.says(t, "clean and level with origin/F44")
	if !r.git.Called("git fetch --quiet") {
		t.Fatal("G6: no fetch before the comparison")
	}
	for _, c := range r.git.Calls() {
		if c.Dir != checkout {
			t.Fatalf("%s ran in %q, not the checkout", c.Line(), c.Dir)
		}
	}
}

// G2, G11: uncommitted paths, tracked or untracked, are refused, named, with the fix and --force.
func TestG2DirtyIsRefusedNamingThePaths(t *testing.T) {
	r := run(t, world{status: " M run.bash\x00?? notes.txt\x00"}, checkout, "--changed")
	if r.code != term.ExitFailure {
		t.Fatalf("exit %d", r.code)
	}
	r.says(t, "run.bash --changed refused", "2 uncommitted path(s)", "run.bash", "notes.txt",
		"git commit", "git stash", "./run.bash --force --changed")
}

// G2: a long list names the first ten and counts the rest.
func TestG2ALongListIsCut(t *testing.T) {
	var status strings.Builder
	for i := range 13 {
		status.WriteString("?? f" + strconv.Itoa(i+1) + "\x00")
	}
	r := run(t, world{status: status.String()}, checkout, "--rerun")
	r.says(t, "13 uncommitted path(s)", "f10", "and 3 more")
	if strings.Contains(r.stderr, "f11") {
		t.Fatalf("names more than ten:\n%s", r.stderr)
	}
}

// G3: every finding is reported together; dirty and behind in one refusal.
func TestG3EveryCauseInOneRefusal(t *testing.T) {
	r := run(t, world{status: " M a\x00", behind: 2}, checkout, "--changed")
	if r.code != term.ExitFailure {
		t.Fatalf("exit %d", r.code)
	}
	r.says(t, "1 uncommitted path(s)", "2 commit(s) behind origin/F44", "git pull --ff-only")
}

// G4: a detached HEAD has no upstream: only the clean check applies, and nothing is fetched.
func TestG4DetachedChecksOnlyTheTree(t *testing.T) {
	r := run(t, world{detached: true}, checkout, "--changed")
	if r.code != term.ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	r.says(t, "detached at 0123456789ab")
	if r.git.Called("git fetch") {
		t.Fatal("fetched for a detached HEAD")
	}
	r = run(t, world{detached: true, status: " M a\x00"}, checkout, "--changed")
	if r.code != term.ExitFailure {
		t.Fatalf("detached and dirty: exit %d", r.code)
	}
}

// G5: a branch with no upstream is refused with the push that sets one; nothing is fetched.
func TestG5NoUpstreamIsRefused(t *testing.T) {
	r := run(t, world{noUpstream: true}, checkout, "--changed")
	if r.code != term.ExitFailure {
		t.Fatalf("exit %d", r.code)
	}
	r.says(t, "F44 has no upstream", "git push -u origin F44", "--force")
	if r.git.Called("git fetch") {
		t.Fatal("fetched with no upstream")
	}
}

// G6: a failed fetch is a refusal with git's words, never a pass.
func TestG6AFailedFetchIsRefused(t *testing.T) {
	r := run(t, world{fetchFails: true}, checkout, "--changed")
	if r.code != term.ExitFailure {
		t.Fatalf("exit %d", r.code)
	}
	r.says(t, "fetch failed", "Could not resolve host", "cannot be told", "--force")
	if r.git.Called("git rev-list") {
		t.Fatal("compared against tracking refs the fetch did not refresh")
	}
}

// G7, G8, G9: behind, ahead and diverged each name the count and their own fix.
func TestG7G8G9BehindAheadDiverged(t *testing.T) {
	for name, c := range map[string]struct {
		w    world
		says []string
	}{
		"behind":   {world{behind: 3}, []string{"3 commit(s) behind origin/F44", "git pull --ff-only"}},
		"ahead":    {world{ahead: 1}, []string{"1 commit(s) ahead of origin/F44", "no remote holds", "git push"}},
		"diverged": {world{ahead: 1, behind: 2}, []string{"diverged from origin/F44", "1 commit(s) of its own", "2 it lacks", "git pull --rebase", "git push"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := run(t, c.w, checkout, "--changed")
			if r.code != term.ExitFailure {
				t.Fatalf("exit %d", r.code)
			}
			r.says(t, c.says...)
			r.says(t, "./run.bash --force --changed")
		})
	}
}

// G10: an upstream that is set but gone after the fetch is a refusal with git's words.
func TestG10AnUpstreamThatIsGone(t *testing.T) {
	r := run(t, world{upstreamErr: true}, checkout, "--changed")
	if r.code != term.ExitFailure {
		t.Fatalf("exit %d", r.code)
	}
	r.says(t, "F44's upstream cannot be read", "no such branch", "git push -u origin F44")
}

// G12: --force runs anyway over every refusal, saying on stderr what it overrode.
func TestG12ForceRunsOverEveryRefusal(t *testing.T) {
	for name, w := range map[string]world{
		"dirty":       {status: " M a\x00"},
		"no upstream": {noUpstream: true},
		"fetch":       {fetchFails: true},
		"gone":        {upstreamErr: true},
		"behind":      {behind: 1},
		"ahead":       {ahead: 1},
		"diverged":    {ahead: 1, behind: 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := run(t, w, "--force", checkout, "--changed")
			if r.code != term.ExitOK {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			r.says(t, "--force: running anyway")
			if strings.Contains(r.stderr, "refused") {
				t.Fatalf("says refused under --force:\n%s", r.stderr)
			}
		})
	}
}

// G12: --force over a clean, level checkout has nothing to override and says the plain pass.
func TestG12ForceOverNothing(t *testing.T) {
	r := run(t, world{}, "--force", checkout, "--changed")
	if r.code != term.ExitOK || strings.Contains(r.stderr, "running anyway") {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

// G13: a git that cannot answer is a fault: exit 1 with git's words, --force or not.
func TestG13AGitFaultIsNotForceable(t *testing.T) {
	for _, broken := range []string{"rev-parse --show-toplevel", "status", "symbolic-ref", "config", "rev-list"} {
		for _, args := range [][]string{{checkout, "--changed"}, {"--force", checkout, "--changed"}} {
			r := run(t, world{brokenGit: broken}, args...)
			if r.code != term.ExitFailure {
				t.Fatalf("%s %v: exit %d", broken, args, r.code)
			}
			r.says(t, "cannot judge the checkout", "fatal: broken")
		}
	}
}

// G16: in a directory inside another checkout git answers for that checkout, so the gate cannot
// judge it, --force or not, and asks git nothing more.
func TestG16ADirectoryInsideAnotherCheckoutIsNotJudged(t *testing.T) {
	outer := t.TempDir()
	inner := filepath.Join(outer, "copy")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{inner, "--changed"}, {"--force", inner, "--changed"}} {
		r := run(t, world{top: outer}, args...)
		if r.code != term.ExitFailure {
			t.Fatalf("%v: exit %d: %s", args, r.code, r.stderr)
		}
		r.says(t, "cannot judge the checkout at "+inner, "git answers for "+outer)
		if n := len(r.git.Calls()); n != 1 {
			t.Fatalf("%v: %d git commands, want only the question of the top level", args, n)
		}
	}
}

// G16: the same directory reached by a symlink is the top level.
func TestG16ASymlinkToTheTopLevelIsJudged(t *testing.T) {
	top := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(top, link); err != nil {
		t.Fatal(err)
	}
	if r := run(t, world{top: top}, link, "--changed"); r.code != term.ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

// G16: a directory that cannot be compared with the top level is a fault, never a pass.
func TestG16ADirectoryThatCannotBeReadIsAFault(t *testing.T) {
	top := t.TempDir()
	gone := filepath.Join(top, "gone")
	for _, w := range []struct{ dir, top string }{{gone, top}, {top, gone}} {
		r := run(t, world{top: w.top}, w.dir, "--changed")
		if r.code != term.ExitFailure {
			t.Fatalf("%+v: exit %d: %s", w, r.code, r.stderr)
		}
		r.says(t, "cannot judge the checkout", "gone")
	}
}

// G14: the command line is [--force] <checkout> [run.bash argument...]; anything else is usage.
func TestG14Usage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"--force"},
		{"--forse", checkout, "--changed"},
		{"relative", "--changed"},
		{"--force", "relative"},
	} {
		r := run(t, world{}, args...)
		if r.code != term.ExitUsage {
			t.Fatalf("%v: exit %d", args, r.code)
		}
		r.says(t, "usage: checkout-gate [--force] <checkout> [run.bash argument...]")
		if len(r.git.Calls()) != 0 {
			t.Fatalf("%v: ran git", args)
		}
	}
}

// G14: asking the gate for help, before the checkout, prints the usage on stdout and exits 0 with
// no git run; a --help after the checkout is run.bash's, and the checkout is judged as ever.
func TestG14Help(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--force", "--help"}, {"--help", checkout}} {
		f := world{}.fake()
		var out, errOut bytes.Buffer
		code := checkoutgate.App{Git: gitx.New(f), Stdout: &out, Stderr: &errOut}.Run(context.Background(), args)
		if code != term.ExitOK || !strings.HasPrefix(out.String(), "usage: checkout-gate [--force] <checkout>") ||
			errOut.Len() != 0 || len(f.Calls()) != 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, git %v", args, code, out.String(), errOut.String(), f.Calls())
		}
	}
	r := run(t, world{behind: 1}, checkout, "--help")
	if r.code != term.ExitFailure {
		t.Fatalf("run.bash's --help was not gated: exit %d: %s", r.code, r.stderr)
	}
	r.says(t, "✗ ./run.bash --help refused")
}

// G11, G14: the refusal names run.bash as it was run, each word quoted for a shell, and the
// command to run anyway puts --force first, where a single play's arguments cannot swallow it.
func TestG14TheRefusalRepeatsTheCommandLine(t *testing.T) {
	for name, c := range map[string]struct {
		words   []string
		refused string
		anyway  string
	}{
		"plain install": {nil, "✗ ./run.bash refused", "To run anyway: ./run.bash --force\n"},
		"single play": {
			[]string{"playbooks/imports/play-a.yml", "-e", "a b"},
			"✗ ./run.bash playbooks/imports/play-a.yml -e 'a b' refused",
			"To run anyway: ./run.bash --force playbooks/imports/play-a.yml -e 'a b'\n",
		},
		"two options": {
			[]string{"--headless", "--optional-only"},
			"✗ ./run.bash --headless --optional-only refused",
			"To run anyway: ./run.bash --force --headless --optional-only\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := run(t, world{behind: 1}, append([]string{checkout}, c.words...)...)
			if r.code != term.ExitFailure {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			r.says(t, c.refused, c.anyway)
		})
	}
}

// G15: a failed write of the verdict is a failure.
func TestG15AnUnwritableStderrFails(t *testing.T) {
	f := world{}.fake()
	code := checkoutgate.App{Git: gitx.New(f), Stderr: failWriter{}}.Run(context.Background(), []string{checkout, "--changed"})
	if code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }
