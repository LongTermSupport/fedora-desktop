package unsigned

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

const (
	head    = "1111111111111111111111111111111111111111"
	tipA    = "4444444444444444444444444444444444444444"
	tipB    = "5555555555555555555555555555555555555555"
	signed1 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	bare1   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	bare2   = "cccccccccccccccccccccccccccccccccccccccc"
)

type fake struct {
	argv string
	res  proc.Result
	err  error
	dir  string
}

func (f *fake) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	if strings.Join(c.Argv, " ") == "git rev-parse --show-toplevel" {
		return proc.Result{Stdout: c.Dir + "\n"}, nil
	}
	f.argv = strings.Join(c.Argv, " ")
	f.dir = c.Dir
	return f.res, f.err
}

// signedCommit is rev-list --format=raw's record of a commit with an SSH signature, its
// continuation lines indented by one space, as git writes them.
func signedCommit(sha, subject string) string {
	return "commit " + sha + "\ntree 9\nparent 8\nauthor a <a@x> 1 +0000\ncommitter a <a@x> 1 +0000\n" +
		"gpgsig -----BEGIN SSH SIGNATURE-----\n U1NIU0lH\n -----END SSH SIGNATURE-----\n\n    " + subject + "\n"
}

func bareCommit(sha, subject string, parents ...string) string {
	rec := "commit " + sha + "\ntree 9\n"
	for _, p := range parents {
		rec += "parent " + p + "\n"
	}
	return rec + "author a <a@x> 1 +0000\ncommitter a <a@x> 1 +0000\n\n    " + subject + "\n    gpgsig is only a word here\n"
}

// A commit with no gpgsig header is named, a signed one is not, and the word in a message is not
// a signature.
func TestFindNamesTheCommitsWithNoSignature(t *testing.T) {
	f := &fake{res: proc.Result{Stdout: signedCommit(signed1, "signed work") +
		bareCommit(bare1, "bare work", "8") + bareCommit(bare2, "Merge branch x", "8", "7")}}
	got, err := Find(context.Background(), f, "/repo", head, []string{tipA, tipB})
	if err != nil {
		t.Fatal(err)
	}
	want := []Commit{{SHA: bare1, Subject: "bare work"}, {SHA: bare2, Subject: "Merge branch x", Merge: true}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v want %+v", got, want)
	}
	if f.argv != "git rev-list --format=raw "+head+" --not "+tipA+" "+tipB || f.dir != "/repo" {
		t.Fatalf("asked %q in %q", f.argv, f.dir)
	}
}

func TestFindOfOnlySignedCommitsFindsNone(t *testing.T) {
	f := &fake{res: proc.Result{Stdout: signedCommit(signed1, "signed work")}}
	got, err := Find(context.Background(), f, "/repo", head, []string{tipA})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// With no base the walk would be the whole history, which is not the range of a push.
func TestFindWithNoBaseCannotJudge(t *testing.T) {
	f := &fake{}
	if _, err := Find(context.Background(), f, "/repo", head, nil); err == nil || f.argv != "" {
		t.Fatalf("err %v, asked %q", err, f.argv)
	}
}

func TestFindWhoseGitFailsCannotJudge(t *testing.T) {
	for _, f := range []*fake{
		{err: errors.New("exec: git not found")},
		{res: proc.Result{Code: 128, Stderr: "fatal: bad object"}},
	} {
		if _, err := Find(context.Background(), f, "/repo", head, []string{tipA}); err == nil {
			t.Fatal("no error")
		}
	}
}

func TestLinesNameEachCommitAndTheFix(t *testing.T) {
	text := strings.Join(Lines([]Commit{{SHA: bare1, Subject: "bare work"}, {SHA: bare2, Subject: "Merge branch x", Merge: true}}, tipA), "\n")
	for _, want := range []string{
		RuleID, bare1[:12], "bare work", bare2[:12], "Merge branch x", "(merge)",
		"git rebase --rebase-merges -S " + tipA, "new commit ids", "CLAUDE/QA.md#" + RuleID,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}
