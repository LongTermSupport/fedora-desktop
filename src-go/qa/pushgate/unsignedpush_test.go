package pushgate

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/unsigned"
)

const (
	bareSHA   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	signedSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	// moveCI moves an existing ci/ branch, which is how a commit reaches CI: the branch is created
	// at a line's tip first, then takes the commit as a fast-forward.
	moveCI = "refs/heads/topic " + tip + " refs/heads/ci/topic " + f44Tip + "\n"
)

// listKey is the question the gate asks git for the commits a push adds beyond the lines' tips.
const listKey = "git rev-list --format=raw " + tip + " --not " + f44Tip + " " + f43Tip

func rawSigned(sha string) string {
	return "commit " + sha + "\ntree 9\nparent 8\ngpgsig -----BEGIN SSH SIGNATURE-----\n U1NIU0lH\n -----END SSH SIGNATURE-----\n\n    signed work\n"
}

func rawBare(sha string) string {
	return "commit " + sha + "\ntree 9\nparent 8\nauthor a <a@x> 1 +0000\n\n    bare work\n"
}

// signatures makes git answer the commits the push adds beyond the lines' tips.
func (r *rig) signatures(raw string) {
	r.lineTips(knownTips)
	r.runner.answers[listKey] = proc.Result{Stdout: raw}
}

// An unsigned commit reaching a ci/ branch is refused there, naming the commit and the fix,
// before CI spends an hour on a commit F44 will refuse.
func TestAnUnsignedCommitOnACIBranchIsRefused(t *testing.T) {
	r := newRig(t)
	r.signatures(rawSigned(signedSHA) + rawBare(bareSHA))
	if code := r.run(moveCI); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if r.asked("gh ") {
		t.Fatalf("asked GitHub: %v", r.runner.ran)
	}
	r.says(unsigned.RuleID, bareSHA[:12], "bare work", "git rebase --rebase-merges -S "+f44Tip, "CLAUDE/QA.md#"+unsigned.RuleID)
	if strings.Contains(r.text(), signedSHA[:12]) {
		t.Fatalf("names a signed commit: %s", r.text())
	}
}

func TestOnlySignedCommitsOnACIBranchGo(t *testing.T) {
	r := newRig(t)
	r.signatures(rawSigned(signedSHA))
	if code := r.run(moveCI); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// The protected line itself is judged too, for a push from a place with no ci/ step.
func TestAnUnsignedCommitPushedToAProtectedLineIsRefusedBeforeCIIsAsked(t *testing.T) {
	r := newRig(t)
	r.signatures(rawBare(bareSHA))
	if code := r.run("refs/heads/topic " + tip + " refs/heads/F44 " + f44Tip + "\n"); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if r.asked("gh ") {
		t.Fatalf("asked GitHub: %v", r.runner.ran)
	}
	r.says(unsigned.RuleID, bareSHA[:12])
}

// A work branch is a backup, never judged: only the branches that head for a protected line are.
func TestAnUnsignedCommitOnAWorkBranchIsNotJudged(t *testing.T) {
	r := newRig(t)
	if code := r.run("refs/heads/topic " + tip + " refs/heads/topic " + old + "\n"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if len(r.runner.ran) != 0 {
		t.Fatalf("asked %v", r.runner.ran)
	}
}

func TestACIBranchWhoseSignaturesCannotBeReadCannotBeJudged(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	r.runner.errs[listKey] = errors.New("exec: git not found")
	if code := r.run(moveCI); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// With no line's tip known, the branch's own old tip is the base; a new branch with none is
// told to fetch.
func TestWithNoLineTipKnownTheBranchsOldTipIsTheBase(t *testing.T) {
	r := newRig(t)
	r.lineTips("")
	r.runner.answers["git rev-list --format=raw "+tip+" --not "+f44Tip] = proc.Result{Stdout: rawBare(bareSHA)}
	if code := r.run(moveCI); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says(unsigned.RuleID, bareSHA[:12], "git rebase --rebase-merges -S "+f44Tip)
}

func TestANewCIBranchAtALineTipAddsNoCommitToJudge(t *testing.T) {
	r := newRig(t)
	r.lineTips(knownTips)
	if code := r.run("refs/heads/F44 " + f44Tip + " refs/heads/ci/topic " + prepush.ZeroID + "\n"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}
