package extractedtrees

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const oneRow = "# header\nsrc-go/internal/clock\tgithub.com/example/kit\n"

// fakeEnv is a repository at /repo whose table is the given text and whose git answers from
// the replies, keyed by the git arguments joined with spaces.
type fakeEnv struct {
	table   string
	noTable bool
	vars    map[string]string
	replies map[string]string
	calls   []string
	out     bytes.Buffer
	errOut  bytes.Buffer
}

func (f *fakeEnv) env() Env {
	return Env{
		Stdout:  &f.out,
		Stderr:  &f.errOut,
		Cwd:     "/repo",
		Resolve: func(p string) (string, error) { return p, nil },
		Getenv:  func(k string) string { return f.vars[k] },
		ReadFile: func(p string) ([]byte, error) {
			if p != filepath.Join("/repo", TablePath) || f.noTable {
				return nil, fs.ErrNotExist
			}
			return []byte(f.table), nil
		},
		Git: func(_ context.Context, root string, args ...string) (string, error) {
			if root != "/repo" {
				return "", errors.New("git run outside the root: " + root)
			}
			key := strings.Join(args, " ")
			f.calls = append(f.calls, key)
			reply, ok := f.replies[key]
			if ref, isFork := strings.CutPrefix(key, "merge-base HEAD "); isFork && !ok {
				// Unless a test says otherwise, HEAD contains the base: it is its own split point.
				return ref + "\n", nil
			}
			if !ok {
				return "", errors.New("unexpected git " + key)
			}
			return reply, nil
		},
	}
}

func (f *fakeEnv) run(args ...string) ExitCode {
	return Main(args, f.env())
}

func diffKey(base string) string {
	return "diff --numstat --no-renames --diff-filter=d -z " + base + " --"
}

const untrackedKey = "ls-files -z --others --exclude-standard"

func TestNoRowNoGitAndPasses(t *testing.T) {
	f := &fakeEnv{table: "# header only\n"}
	if code := f.run(); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, f.errOut.String())
	}
	if len(f.calls) != 0 {
		t.Fatalf("git was asked %v with nothing frozen", f.calls)
	}
	if !strings.HasPrefix(f.out.String(), "EXTRACTED-TREES-OK: ") {
		t.Fatalf("stdout %q", f.out.String())
	}
}

// Red: a change under a listed tree fails, naming the repository the tree now lives in.
func TestAChangeUnderAFrozenTreeFailsNamingTheRepository(t *testing.T) {
	f := &fakeEnv{table: oneRow, replies: map[string]string{
		diffKey("abc123"): "4\t0\tdocs/x.md\x001\t2\tsrc-go/internal/clock/clock.go\x00",
		untrackedKey:      "src-go/internal/clock/new.go\x00",
	}}
	if code := f.run("--base", "abc123"); code != ExitFailed {
		t.Fatalf("exit %d, stdout %s", code, f.out.String())
	}
	errText := f.errOut.String()
	for _, want := range []string{"src-go/internal/clock/clock.go", "src-go/internal/clock/new.go", "github.com/example/kit", TablePath} {
		if !strings.Contains(errText, want) {
			t.Errorf("stderr lacks %q: %s", want, errText)
		}
	}
	if strings.Contains(errText, "docs/x.md") || f.out.Len() != 0 {
		t.Errorf("a file beside the tree was named, or stdout carried text: %q %q", errText, f.out.String())
	}
}

// Issue 675: a base that moved on since HEAD split from it is diffed from that split point, so
// a change the base took since then is not judged as this branch's.
func TestABaseThatMovedOnIsDiffedFromWhereHeadSplitFromIt(t *testing.T) {
	f := &fakeEnv{table: oneRow, replies: map[string]string{
		"merge-base HEAD origin/F44": "fork1\n",
		diffKey("fork1"):             "1\t0\tdocs/x.md\x00",
		untrackedKey:                 "",
	}}
	if code := f.run("--base", "origin/F44"); code != ExitOK {
		t.Fatalf("exit %d, stderr %s, git %v", code, f.errOut.String(), f.calls)
	}
}

// Green: the same change passes without the row.
func TestTheSameChangePassesWithoutTheRow(t *testing.T) {
	f := &fakeEnv{table: "# header\nsrc-go/internal/other\tgithub.com/example/kit\n", replies: map[string]string{
		diffKey("abc123"): "1\t0\tsrc-go/internal/clock/clock.go\x00",
		untrackedKey:      "",
	}}
	if code := f.run("--base", "abc123"); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, f.errOut.String())
	}
	if !strings.Contains(f.out.String(), "1 changed file(s) judged against 1 extracted tree(s)") {
		t.Fatalf("stdout %q", f.out.String())
	}
}

// The owner's decision: a change to a frozen file that only removes lines passes; the four removal-only edits
// Unit T makes (13, 9, 3 and 20 lines removed, none added) are the case.
func TestARemovalOnlyChangeToAFrozenFilePasses(t *testing.T) {
	f := &fakeEnv{table: oneRow, replies: map[string]string{
		diffKey("abc123"): "0\t13\tsrc-go/internal/clock/clock.go\x000\t9\tsrc-go/internal/clock/wall.go\x000\t2\tdocs/x.md\x00",
		untrackedKey:      "",
	}}
	if code := f.run("--base", "abc123"); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, f.errOut.String())
	}
	if !strings.Contains(f.out.String(), "3 changed file(s)") || !strings.Contains(f.out.String(), "2 only remove lines under a frozen tree") {
		t.Fatalf("stdout %q", f.out.String())
	}
}

// The owner's decision: an added line, an added (even empty) file, a mode-only change or a binary change under a
// frozen tree still fails; only a change that removes lines and adds none passes.
func TestAnythingButALineRemovalUnderAFrozenTreeFails(t *testing.T) {
	for name, numstat := range map[string]string{
		"one line added":   "1\t20\tsrc-go/internal/clock/clock.go\x00",
		"empty file added": "0\t0\tsrc-go/internal/clock/empty.go\x00",
		"binary changed":   "-\t-\tsrc-go/internal/clock/blob.bin\x00",
	} {
		f := &fakeEnv{table: oneRow, replies: map[string]string{diffKey("abc123"): numstat, untrackedKey: ""}}
		if code := f.run("--base", "abc123"); code != ExitFailed {
			t.Errorf("%s: exit %d, stdout %s", name, code, f.out.String())
		}
	}
}

func TestAnUnreadableNumstatCannotRun(t *testing.T) {
	for name, numstat := range map[string]string{
		"no tabs":        "src-go/internal/clock/clock.go\x00",
		"not a number":   "x\t1\tsrc-go/internal/clock/clock.go\x00",
		"empty path":     "0\t1\t\x00",
		"half binary":    "-\t1\tsrc-go/internal/clock/clock.go\x00",
		"negative count": "0\t-1\tsrc-go/internal/clock/clock.go\x00",
	} {
		f := &fakeEnv{table: oneRow, replies: map[string]string{diffKey("abc123"): numstat, untrackedKey: ""}}
		if code := f.run("--base", "abc123"); code != ExitCannotRun {
			t.Errorf("%s: exit %d, stderr %s", name, code, f.errOut.String())
		}
	}
}

func TestTheBaseComesFromTheVariableThenFromOriginsDefaultBranch(t *testing.T) {
	f := &fakeEnv{table: oneRow, vars: map[string]string{BaseVariable: "fromci"}, replies: map[string]string{
		diffKey("fromci"): "", untrackedKey: "",
	}}
	if code := f.run(); code != ExitOK {
		t.Fatalf("variable: exit %d, stderr %s", code, f.errOut.String())
	}
	f = &fakeEnv{table: oneRow, replies: map[string]string{
		"symbolic-ref --quiet refs/remotes/origin/HEAD": "refs/remotes/origin/main\n",
		"merge-base HEAD refs/remotes/origin/main":      "def456\n",
		diffKey("def456"): "", untrackedKey: "",
	}}
	if code := f.run(); code != ExitOK {
		t.Fatalf("merge-base: exit %d, stderr %s", code, f.errOut.String())
	}
}

func TestNoBaseCannotRun(t *testing.T) {
	f := &fakeEnv{table: oneRow, replies: map[string]string{}}
	if code := f.run(); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(f.errOut.String(), BaseVariable) {
		t.Fatalf("the error does not say how to give a base: %s", f.errOut.String())
	}
}

func TestFilesModeJudgesTheListWithoutGit(t *testing.T) {
	f := &fakeEnv{table: oneRow}
	if code := f.run("--files", "src-go/internal/clock/a.go", "docs/b.md"); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
	if len(f.calls) != 0 {
		t.Fatalf("git asked %v in --files mode", f.calls)
	}
	f = &fakeEnv{table: oneRow}
	if code := f.run("--files", "docs/b.md"); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, f.errOut.String())
	}
}

func TestAMissingOrBadTableCannotRun(t *testing.T) {
	f := &fakeEnv{noTable: true}
	if code := f.run(); code != ExitCannotRun || !strings.Contains(f.errOut.String(), TablePath) {
		t.Fatalf("missing table: exit %d, stderr %s", code, f.errOut.String())
	}
	f = &fakeEnv{table: "only-one-column\n"}
	if code := f.run(); code != ExitCannotRun || !strings.Contains(f.errOut.String(), "line 1") {
		t.Fatalf("bad table: exit %d, stderr %s", code, f.errOut.String())
	}
}

func TestAGitFailureCannotRun(t *testing.T) {
	f := &fakeEnv{table: oneRow, replies: map[string]string{}}
	if code := f.run("--base", "abc123"); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
}

func TestUsage(t *testing.T) {
	f := &fakeEnv{table: oneRow}
	if code := f.run("--help"); code != ExitOK || !strings.Contains(f.out.String(), "usage: qa-extracted-trees") {
		t.Fatalf("--help: exit %d, %s", code, f.out.String())
	}
	for _, args := range [][]string{{"--nope"}, {"--base"}, {"--root"}, {"--base", "x", "--files", "a"}, {"--files"}} {
		f = &fakeEnv{table: oneRow}
		if code := f.run(args...); code != ExitCannotRun {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestRootFlagReadsTheTableThere(t *testing.T) {
	f := &fakeEnv{table: oneRow}
	env := f.env()
	var read []string
	env.Cwd = "/elsewhere"
	env.ReadFile = func(p string) ([]byte, error) {
		read = append(read, p)
		return []byte("# h\n"), nil
	}
	if code := Main([]string{"--root", "/repo"}, env); code != ExitOK {
		t.Fatalf("exit %d, %s", code, f.errOut.String())
	}
	if code := Main([]string{"--scripts", "/repo/scripts"}, env); code != ExitOK {
		t.Fatalf("--scripts: exit %d, %s", code, f.errOut.String())
	}
	want := filepath.Join("/repo", TablePath)
	if !slices.Equal(read, []string{want, want}) {
		t.Fatalf("read %v", read)
	}
	if code := Main([]string{"--root", "/repo", "--scripts", "/repo/scripts"}, env); code != ExitCannotRun {
		t.Fatalf("--root with --scripts: exit %d", code)
	}
}
