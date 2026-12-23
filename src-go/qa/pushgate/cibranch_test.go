package pushgate

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

const (
	f44Tip   = "4444444444444444444444444444444444444444"
	f43Tip   = "5555555555555555555555555555555555555555"
	tipsKey  = "git for-each-ref --format=%(refname) %(objectname) refs/remotes/origin/F44 refs/remotes/origin/F43 refs/remotes/origin/F45"
	createCI = "refs/heads/topic " + tip + " refs/heads/ci/topic " + prepush.ZeroID + "\n"
)

// lineTips makes git answer the protected lines' tips the checkout knows of the remote, and
// that the pushed commit is no ancestor of any of them.
func (r *rig) lineTips(lines string) {
	r.runner.answers[tipsKey] = proc.Result{Stdout: lines}
	for _, t := range []string{f44Tip, f43Tip} {
		r.runner.answers["git merge-base --is-ancestor "+tip+" "+t] = proc.Result{Code: 1}
		r.runner.answers["git merge-base --is-ancestor "+t+" "+tip] = proc.Result{Code: 0}
		r.runner.answers["git rev-list --count "+tip+" ^"+t] = proc.Result{Stdout: "1\n"}
	}
}

// The commit's own push is the second step, valid once the first has made the branch; it is
// never offered as a flat equal of the first (issue 576).
func TestTheRefusedPushIsNotOfferedAsTheFirstFix(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	if code := r.run(createCI); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	got := r.err.String()
	refused := "git push origin " + tip + ":refs/heads/ci/topic"
	i := strings.Index(got, refused)
	if i < 0 {
		t.Fatalf("the commit's own push is missing:\n%s", got)
	}
	if !strings.Contains(got[:i], "then, only once the branch exists") {
		t.Errorf("the commit's push is not labelled as the second step:\n%s", got)
	}
	if strings.Count(got, refused) != 1 {
		t.Errorf("the refused push appears more than once:\n%s", got)
	}
}

// A commit built on a line's old tip, the line since moved: the line's tip is not an ancestor of
// the commit and the commit is not in the line, so the branch started at the new tip could not be
// fast-forwarded to it. The way out is to bring the line into the commit first.
func TestACommitBehindAMovedLineIsToldToMergeTheLineIn(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	r.runner.answers["git merge-base --is-ancestor "+old+" "+f44Tip] = proc.Result{Code: 1}
	r.runner.answers["git merge-base --is-ancestor "+f44Tip+" "+old] = proc.Result{Code: 1}
	r.runner.answers["git merge-base --is-ancestor "+old+" "+f43Tip] = proc.Result{Code: 1}
	r.runner.answers["git merge-base --is-ancestor "+f43Tip+" "+old] = proc.Result{Code: 0}
	r.runner.answers["git rev-list --count "+old+" ^"+f44Tip] = proc.Result{Stdout: "1\n"}
	r.runner.answers["git rev-list --count "+old+" ^"+f43Tip] = proc.Result{Stdout: "6\n"}
	stdin := "refs/heads/topic " + old + " refs/heads/ci/topic " + prepush.ZeroID + "\n"
	if code := r.run(stdin); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("F44 has moved on from "+old[:12], "git fetch origin", "merge or rebase "+old[:12]+" onto origin/F44")
	if strings.Contains(r.err.String(), "F43 has moved") {
		t.Errorf("F43 is contained in the commit and has not moved on from it:\n%s", r.err.String())
	}
	if strings.Contains(r.err.String(), "git push origin "+old+":refs/heads/ci/topic") {
		t.Errorf("the refused push is suggested:\n%s", r.err.String())
	}
}

// With several lines the commit was built on one of them: only the nearest is told to be merged in.
func TestOnlyTheNearestMovedLineIsNamed(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	for _, tipSha := range []string{f44Tip, f43Tip} {
		r.runner.answers["git merge-base --is-ancestor "+old+" "+tipSha] = proc.Result{Code: 1}
		r.runner.answers["git merge-base --is-ancestor "+tipSha+" "+old] = proc.Result{Code: 1}
	}
	r.runner.answers["git rev-list --count "+old+" ^"+f44Tip] = proc.Result{Stdout: "2\n"}
	r.runner.answers["git rev-list --count "+old+" ^"+f43Tip] = proc.Result{Stdout: "9\n"}
	stdin := "refs/heads/topic " + old + " refs/heads/ci/topic " + prepush.ZeroID + "\n"
	if code := r.run(stdin); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("F44 has moved on from " + old[:12])
	if strings.Contains(r.err.String(), "F43 has moved on") {
		t.Errorf("a line the commit is far from is named:\n%s", r.err.String())
	}
}

// A commit built on a line's current tip (issue 651) has no line that moved on from it: another
// line whose tip it lacks is not named, and the commit's own push is given as the second step.
func TestACommitBuiltOnALineTipIsNotToldAnotherLineMovedOn(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	r.runner.answers["git merge-base --is-ancestor "+tip+" "+f43Tip] = proc.Result{Code: 1}
	r.runner.answers["git merge-base --is-ancestor "+f43Tip+" "+tip] = proc.Result{Code: 1}
	r.runner.answers["git rev-list --count "+tip+" ^"+f43Tip] = proc.Result{Stdout: "3\n"}
	r.runner.answers["git rev-list --count "+tip+" ^"+f44Tip] = proc.Result{Stdout: "1\n"}
	if code := r.run(createCI); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	got := r.err.String()
	if strings.Contains(got, "has moved on") {
		t.Errorf("a line is said to have moved on from a commit built on a current tip:\n%s", got)
	}
	r.says("then, only once the branch exists", "git push origin "+tip+":refs/heads/ci/topic")
}

// A commit a line already holds is told so, not to merge the line into it: that is a no-op.
func TestACommitAlreadyInALineIsToldSo(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	r.runner.answers["git merge-base --is-ancestor "+old+" "+f44Tip] = proc.Result{Code: 0}
	r.runner.answers["git merge-base --is-ancestor "+old+" "+f43Tip] = proc.Result{Code: 1}
	r.runner.answers["git merge-base --is-ancestor "+f43Tip+" "+old] = proc.Result{Code: 0}
	stdin := "refs/heads/topic " + old + " refs/heads/ci/topic " + prepush.ZeroID + "\n"
	if code := r.run(stdin); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says(old[:12] + " is already in origin/F44")
	if strings.Contains(r.err.String(), "merge or rebase") {
		t.Errorf("a commit already in the line is told to merge it in:\n%s", r.err.String())
	}
}

const knownTips = "refs/remotes/origin/F44 " + f44Tip + "\nrefs/remotes/origin/F43 " + f43Tip + "\n"

// A ci/ branch created at a commit the remote already holds carries no commit, so its push
// event lists no changed file: the branch must start at a protected line's tip, and the commit
// then reaches it as a fast-forward, diffed against that tip.
func TestACIBranchCreatedAtTheCommitIsRefused(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	if code := r.run(createCI); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if r.asked("gh ") {
		t.Fatalf("asked GitHub: %v", r.runner.ran)
	}
	r.says(CIBranchRuleID, "refs/heads/ci/topic", tip[:12], "no QA run",
		"git push origin "+f44Tip+":refs/heads/ci/topic", "(F44's tip)",
		"git push origin "+f43Tip+":refs/heads/ci/topic", "(F43's tip)",
		"git push origin "+tip+":refs/heads/ci/topic", "CLAUDE/QA.md#"+CIBranchRuleID)
}

func TestACIBranchCreatedAtALineTipGoes(t *testing.T) {
	for _, at := range []string{f44Tip, f43Tip} {
		r := newRig(t)
		r.lineTips(knownTips)
		if code := r.run("refs/heads/F44 " + at + " refs/heads/ci/topic " + prepush.ZeroID + "\n"); code != ExitOK {
			t.Fatalf("at %s: exit %d: %s", at[:4], code, r.text())
		}
		r.says("no protected branch moves")
	}
}

// Once it exists, the branch moves with no CI verdict asked of GitHub: the fast-forward is what
// CI judges. Only the commits' signatures are read (unsignedpush_test.go).
func TestACIBranchMovedOnIsNotJudgedByCI(t *testing.T) {
	r := newRig(t)
	if code := r.run("refs/heads/topic " + tip + " refs/heads/ci/topic " + f44Tip + "\n"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if r.asked("gh ") {
		t.Fatalf("asked GitHub: %v", r.runner.ran)
	}
}

// With no tip known (no remote-tracking ref, a push to a URL), no start is allowed, and the
// refusal says how to learn the tips.
func TestACIBranchWithNoLineTipKnownIsRefused(t *testing.T) {
	r := newRig(t)
	r.lineTips("")
	if code := r.run(createCI); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says(CIBranchRuleID, "no protected line's tip is known", "git fetch origin")
}

func TestACIBranchWhoseLineTipsCannotBeReadCannotBeJudged(t *testing.T) {
	r := newRig(t)
	r.runner.errs[tipsKey] = errors.New("exec: git not found")
	if code := r.run(createCI); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.runner.errs = map[string]error{}
	r.runner.answers[tipsKey] = proc.Result{Code: 128, Stderr: "fatal: bad"}
	r.out.Reset()
	r.err.Reset()
	if code := r.run(createCI); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !strings.Contains(r.err.String(), "fatal: bad") {
		t.Fatalf("stderr does not carry git's error: %s", r.err.String())
	}
}

func TestOnlyACIBranchIsHeldToALineTip(t *testing.T) {
	r := newRig(t)
	if code := r.run("refs/heads/topic " + tip + " refs/heads/cix/topic " + prepush.ZeroID + "\n" +
		"refs/heads/topic " + tip + " refs/heads/topic " + prepush.ZeroID + "\n"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if len(r.runner.ran) != 0 {
		t.Fatalf("asked %v", r.runner.ran)
	}
}
