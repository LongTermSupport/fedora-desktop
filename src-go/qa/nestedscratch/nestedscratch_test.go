package nestedscratch

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// fakeGit answers each git call by its argument line; a call it does not know fails the test.
type fakeGit struct {
	t       *testing.T
	replies map[string]proc.Result
}

func (f *fakeGit) Run(ctx context.Context, c proc.Cmd) (proc.Result, error) {
	f.t.Helper()
	key := strings.Join(c.Argv, " ")
	if key == "git rev-parse --show-toplevel" {
		return proc.Result{Stdout: c.Dir + "\n"}, nil
	}
	if c.Stdin != nil {
		data, err := io.ReadAll(c.Stdin)
		if err != nil {
			f.t.Fatal(err)
		}
		if len(data) == 0 {
			f.t.Fatalf("git call with an empty stdin: %s", key)
		}
	}
	res, ok := f.replies[key]
	if !ok {
		f.t.Fatalf("unexpected git call: %s", key)
	}
	return res, ctx.Err()
}

// rig is one run's environment and what it wrote.
type rig struct {
	env      Env
	out, err bytes.Buffer
}

func newRig(t *testing.T, g proc.Runner, stdin string) *rig {
	t.Helper()
	r := &rig{}
	r.env = Env{Stdout: &r.out, Stderr: &r.err, Stdin: strings.NewReader(stdin), Cwd: t.TempDir(), Run: g}
	return r
}

const (
	blobA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	blobB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	zero  = "0000000000000000000000000000000000000000"
)

func TestJudge(t *testing.T) {
	for _, tc := range []struct {
		path string
		size int64
		want int
	}{
		{"untracked/.gitignore", 10, 0},
		{"src-go/untracked/.gitignore", 10, 1},
		{"src-go/untracked/scratch/tmp.1/driver", 10, 1},
		{"untracked/scratch/x", 10, 1},
		{"CLAUDE/Plan/00001-x/untracked/note.md", 10, 1},
		{"untracked", 10, 1},
		{"src-go/untrackedaudit/audit.go", 10, 0},
		{"docs/not-untracked/x", 10, 0},
		{"files/big.bin", SizeLimit, 0},
		{"files/big.bin", SizeLimit + 1, 1},
		{"src-go/untracked/x", SizeLimit + 1, 2},
	} {
		if got := len(Judge(tc.path, tc.size)); got != tc.want {
			t.Errorf("Judge(%q, %d) = %d reasons, want %d", tc.path, tc.size, got, tc.want)
		}
	}
}

func logKey(sel string) string {
	return "git log --raw --no-abbrev --no-renames --diff-merges=combined --diff-filter=AMT --format=%x01%H " + sel
}

const batchKey = "git cat-file --batch-check=%(objectname) %(objecttype) %(objectsize)"

func TestRangeReportsAPathAddedThenDeletedInTheSameRange(t *testing.T) {
	g := &fakeGit{t: t, replies: map[string]proc.Result{
		logKey("base..tip"): {Stdout: "\x01c1\n:000000 100644 " + zero + " " + blobA + " A\tsrc-go/untracked/scratch/tmp.1/driver\n\x01c2\n:000000 100644 " + zero + " " + blobB + " A\tdocs/ok.md\n"},
		batchKey:            {Stdout: blobA + " blob 10000000\n" + blobB + " blob 5\n"},
	}}
	r := newRig(t, g, "")
	if code := Main([]string{"range", "base..tip"}, r.env); code != ExitFindings {
		t.Fatalf("exit %d, out %q err %q", code, &r.out, &r.err)
	}
	for _, want := range []string{"c1", "src-go/untracked/scratch/tmp.1/driver", "untracked/", "limit"} {
		if !strings.Contains(r.err.String(), want) {
			t.Errorf("report lacks %q: %s", want, &r.err)
		}
	}
	if strings.Contains(r.err.String(), "docs/ok.md") {
		t.Errorf("a clean path was reported: %s", &r.err)
	}
}

func TestCleanRangeIsGreen(t *testing.T) {
	g := &fakeGit{t: t, replies: map[string]proc.Result{
		logKey("base..tip"): {Stdout: "\x01c2\n:000000 100644 " + zero + " " + blobB + " A\tdocs/ok.md\n"},
		batchKey:            {Stdout: blobB + " blob 5\n"},
	}}
	r := newRig(t, g, "")
	if code := Main([]string{"range", "base..tip"}, r.env); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.out.String(), "NESTED-SCRATCH-OK") {
		t.Fatalf("no verdict line: %q", &r.out)
	}
}

func TestStagedJudgesTheStagedAdditions(t *testing.T) {
	g := &fakeGit{t: t, replies: map[string]proc.Result{
		"git diff --cached --raw --no-abbrev --no-renames --diff-filter=AMT": {Stdout: ":000000 100644 " + zero + " " + blobA + " A\tuntracked/.gitignore\n:000000 100644 " + zero + " " + blobB + " A\tx/untracked/y\n"},
		batchKey: {Stdout: blobA + " blob 5\n" + blobB + " blob 5\n"},
	}}
	r := newRig(t, g, "")
	if code := Main([]string{"staged"}, r.env); code != ExitFindings {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.err.String(), "x/untracked/y") || strings.Contains(r.err.String(), "staged: untracked/.gitignore") {
		t.Fatalf("report: %s", &r.err)
	}
}

func TestPushJudgesEveryCommitTheRemoteLacks(t *testing.T) {
	sha := "1111111111111111111111111111111111111111"
	g := &fakeGit{t: t, replies: map[string]proc.Result{
		logKey(sha + " --not --remotes=origin"): {Stdout: "\x01c1\n:000000 100644 " + zero + " " + blobA + " A\ta/untracked/b\n"},
		batchKey:                                {Stdout: blobA + " blob 5\n"},
	}}
	r := newRig(t, g, "refs/heads/x "+sha+" refs/heads/x "+zero+"\nrefs/heads/gone "+zero+" refs/heads/gone "+sha+"\n")
	if code := Main([]string{"push", "origin", "git@example.com:o/r.git"}, r.env); code != ExitFindings {
		t.Fatalf("exit %d: %s", code, &r.err)
	}
}

func TestTreeJudgesEveryTrackedFile(t *testing.T) {
	g := &fakeGit{t: t, replies: map[string]proc.Result{
		"git ls-tree -r -l -z HEAD": {Stdout: "100644 blob " + blobA + "       5\tuntracked/.gitignore\x00100644 blob " + blobB + " 9999999\tf/untracked/big\x00160000 commit " + blobA + "       -\tsub\x00"},
	}}
	r := newRig(t, g, "")
	if code := Main([]string{"tree", "HEAD"}, r.env); code != ExitFindings {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.err.String(), "f/untracked/big") || strings.Contains(r.err.String(), "sub") {
		t.Fatalf("report: %s", &r.err)
	}
}

func TestUsageAndUnjudgeable(t *testing.T) {
	r := newRig(t, &fakeGit{t: t}, "")
	if code := Main(nil, r.env); code != ExitCannotRun {
		t.Fatalf("no command: exit %d", code)
	}
	if code := Main([]string{"range"}, r.env); code != ExitCannotRun {
		t.Fatalf("range without a revision: exit %d", code)
	}
	failing := &fakeGit{t: t, replies: map[string]proc.Result{"git ls-tree -r -l -z HEAD": {Code: 128, Stderr: "bad"}}}
	r = newRig(t, failing, "")
	if code := Main([]string{"tree", "HEAD"}, r.env); code != ExitCannotRun {
		t.Fatalf("git failure: exit %d", code)
	}
	for name, cut := range map[string]proc.Result{
		"timed out": {TimedOut: true},
		"leftover":  {Leftover: true},
		"failed":    {Code: 128, Leftover: true},
	} {
		cutShort := &fakeGit{t: t, replies: map[string]proc.Result{"git ls-tree -r -l -z HEAD": cut}}
		r = newRig(t, cutShort, "")
		if code := Main([]string{"tree", "HEAD"}, r.env); code != ExitCannotRun {
			t.Fatalf("git %s, cut short: exit %d", name, code)
		}
		if cut.Leftover && !strings.Contains(r.err.String(), "left a process") {
			t.Fatalf("git %s: the process left behind is not named: %s", name, r.err.String())
		}
	}
}

// A raw line the gate cannot read (git's format changed, or a field it never met) must stop the
// gate as unable to judge, never be skipped: skipping it would pass a range unread (#631).
func TestAnUnreadableRawLineIsExitTwoNotASilentPass(t *testing.T) {
	for name, line := range map[string]string{
		"too few fields":      ":000000 100644 " + zero + " A\tsrc-go/untracked/x",
		"combined miscounted": "::100644 100644 " + zero + " " + blobA + " AA\tsrc-go/untracked/x",
		"no path":             ":000000 100644 " + zero + " " + blobA + " A",
		"empty path":          ":000000 100644 " + zero + " " + blobA + " A\t",
		"too many fields":     ":000000 100644 " + zero + " " + blobA + " A extra\tsrc-go/untracked/x",
	} {
		g := &fakeGit{t: t, replies: map[string]proc.Result{
			logKey("base..tip"): {Stdout: "\x01c1\n" + line + "\n"},
		}}
		r := newRig(t, g, "")
		if code := Main([]string{"range", "base..tip"}, r.env); code != ExitCannotRun {
			t.Errorf("%s: exit %d, want %d; err %q", name, code, ExitCannotRun, &r.err)
		}
		if !strings.Contains(r.err.String(), "raw") {
			t.Errorf("%s: the refusal does not name the unreadable raw line: %q", name, &r.err)
		}
	}
}

// The staged route (the pre-commit hook) refuses an unreadable raw line as the range route does.
func TestAnUnreadableStagedLineIsExitTwo(t *testing.T) {
	g := &fakeGit{t: t, replies: map[string]proc.Result{
		"git diff --cached --raw --no-abbrev --no-renames --diff-filter=AMT": {Stdout: ":000000 100644 " + zero + " A\tsrc-go/untracked/x\n"},
	}}
	r := newRig(t, g, "")
	if code := Main([]string{"staged"}, r.env); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d; err %q", code, ExitCannotRun, &r.err)
	}
	if !strings.Contains(r.err.String(), "staged: unreadable raw") {
		t.Errorf("the refusal does not name the staged line: %q", &r.err)
	}
}

// A submodule (mode 160000) is a commit, not a blob: it has no size to weigh and is not judged.
func TestASubmoduleIsNotWeighed(t *testing.T) {
	g := &fakeGit{t: t, replies: map[string]proc.Result{
		logKey("base..tip"): {Stdout: "\x01c1\n:000000 160000 " + zero + " " + blobA + " A\tuntracked/scratch/sub\n"},
	}}
	r := newRig(t, g, "")
	if code := Main([]string{"range", "base..tip"}, r.env); code != ExitOK {
		t.Fatalf("a submodule was weighed or judged: exit %d, err %q", code, &r.err)
	}
}

// gitIn runs real git in dir.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{
		Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...),
		Dir:  dir,
	})
	if err != nil || res.Code != 0 {
		t.Fatalf("git %v: %v %+v", args, err, res)
	}
	return strings.TrimSpace(res.Stdout)
}

func put(t *testing.T, root, rel string, size int) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func realRun(root string, args ...string) (ExitCode, string) {
	r := &rig{}
	r.env = Env{Stdout: &r.out, Stderr: &r.err, Cwd: root, Run: proc.OS{}}
	code := Main(args, r.env)
	return code, r.out.String() + r.err.String()
}

// The incident: a build output under src-go/untracked/scratch/ was added in one commit and removed
// by a later one in the same push, so the pushed tree was clean and only the range holds it.
func TestRealRepositoryAddedThenDeletedFileIsRedInTheRangeAndGreenOtherwise(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	put(t, root, "README.md", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "base")
	base := gitIn(t, root, "rev-parse", "HEAD")

	put(t, root, "docs/a.md", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "clean")
	if code, text := realRun(root, "range", base+"..HEAD"); code != ExitOK {
		t.Fatalf("clean range: exit %d: %s", code, text)
	}

	put(t, root, "src-go/untracked/scratch/tmp.1/driver", 64)
	gitIn(t, root, "add", "-f", ".")
	gitIn(t, root, "commit", "-q", "-m", "scratch committed")
	gitIn(t, root, "rm", "-q", "-r", "src-go/untracked")
	gitIn(t, root, "commit", "-q", "-m", "scratch removed")

	if code, text := realRun(root, "tree", "HEAD"); code != ExitOK {
		t.Fatalf("the pushed tree is clean, exit %d: %s", code, text)
	}
	code, text := realRun(root, "range", base+"..HEAD")
	if code != ExitFindings || !strings.Contains(text, "src-go/untracked/scratch/tmp.1/driver") {
		t.Fatalf("the range must be red on the incident: exit %d: %s", code, text)
	}

	put(t, root, "big/blob.bin", int(SizeLimit)+1)
	gitIn(t, root, "add", ".")
	if code, text := realRun(root, "staged"); code != ExitFindings || !strings.Contains(text, "big/blob.bin") {
		t.Fatalf("staged oversize file: exit %d: %s", code, text)
	}
}

// A merge commit can add a file that neither parent holds (a merge resolved by hand, or a merge of
// two lines that each hold half): git log shows a merge no diff by default, so only the merge's
// diff against its first parent holds that file.
func TestRealRepositoryMergeThatAddsTheScratchItselfIsRedInTheRange(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	put(t, root, "README.md", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "base")
	base := gitIn(t, root, "rev-parse", "HEAD")

	gitIn(t, root, "switch", "-q", "-c", "side")
	put(t, root, "docs/side.md", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "side")
	gitIn(t, root, "switch", "-q", "main")
	put(t, root, "docs/main.md", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "main")

	gitIn(t, root, "merge", "-q", "--no-ff", "--no-commit", "side")
	put(t, root, "src-go/untracked/scratch/merged.txt", 64)
	gitIn(t, root, "add", "-f", ".")
	gitIn(t, root, "commit", "-q", "-m", "merge that carries scratch")

	code, text := realRun(root, "range", base+"..HEAD")
	if code != ExitFindings || !strings.Contains(text, "src-go/untracked/scratch/merged.txt") {
		t.Fatalf("the range must be red on a file the merge itself adds: exit %d: %s", code, text)
	}
}

// The CI incident: the line already held tracked scratch (removed later by its sweep), and a topic
// merged the line in. The merge takes that file from its second parent unchanged; it adds nothing
// of its own, and the file is already on the base the range starts at, so the range is green.
func TestRealRepositoryMergeOfTheLineIntoATopicIsNotChargedWithTheLinesFiles(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	put(t, root, "README.md", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "root")

	gitIn(t, root, "switch", "-q", "-c", "topic")
	put(t, root, "docs/topic.md", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "topic")

	gitIn(t, root, "switch", "-q", "main")
	put(t, root, "src-go/untracked/scratch/old.txt", 64)
	put(t, root, "data/big.bin", int(SizeLimit)+1)
	gitIn(t, root, "add", "-f", ".")
	gitIn(t, root, "commit", "-q", "-m", "the line's old scratch")
	line := gitIn(t, root, "rev-parse", "HEAD")

	gitIn(t, root, "switch", "-q", "topic")
	gitIn(t, root, "merge", "-q", "--no-ff", "-m", "merge the line into topic", "main")

	if code, text := realRun(root, "range", line+"..HEAD"); code != ExitOK {
		t.Fatalf("a merge taking the line's files unchanged adds none of its own: exit %d: %s", code, text)
	}
}

// A small file that grows past the limit in one commit and shrinks again in the next is in no
// pushed tree, so only the modification in the range holds the oversize blob.
func TestRealRepositoryFileGrownPastTheLimitThenShrunkIsRedInTheRange(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	put(t, root, "data/blob.bin", 3)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "base")
	base := gitIn(t, root, "rev-parse", "HEAD")

	put(t, root, "data/blob.bin", int(SizeLimit)+1)
	gitIn(t, root, "commit", "-q", "-a", "-m", "grown")
	put(t, root, "data/blob.bin", 3)
	gitIn(t, root, "commit", "-q", "-a", "-m", "shrunk")

	if code, text := realRun(root, "tree", "HEAD"); code != ExitOK {
		t.Fatalf("the pushed tree is clean, exit %d: %s", code, text)
	}
	if code, text := realRun(root, "range", base+"..HEAD"); code != ExitFindings || !strings.Contains(text, "data/blob.bin") {
		t.Fatalf("the range must be red on the grown file: exit %d: %s", code, text)
	}
}
