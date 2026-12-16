package pushgate

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// parentsKey is the question the gate asks git of a pushed commit: its parents.
func parentsKey(sha string) string { return "git rev-list --parents -n 1 " + sha }

// parents makes git answer the pushed commit's parents, first parent first.
func (r *rig) parents(parents ...string) {
	r.runner.answers[parentsKey(tip)] = proc.Result{Stdout: tip + " " + strings.Join(parents, " ") + "\n"}
}

const moveF44 = "refs/heads/topic " + tip + " refs/heads/F44 " + f44Tip + "\n"

// A protected line lands work only as a signed merge commit whose first parent is the line's old
// tip (the owner's rule of 10 Dec, issue #622): a fast-forward to a topic commit is refused
// before GitHub is asked, naming the merge route.
func TestAProtectedLineMovedToANonMergeCommitIsRefused(t *testing.T) {
	r := newRig(t)
	r.parents(f44Tip)
	if code := r.run(moveF44); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if r.asked("gh ") {
		t.Fatalf("asked GitHub: %v", r.runner.ran)
	}
	r.says("protected-move-not-merge-commit", "is not a merge commit", "git merge --no-ff -S", "CLAUDE/QA.md#protected-move-not-merge-commit")
}

func TestAMergeWhoseFirstParentIsNotTheLinesTipIsRefused(t *testing.T) {
	r := newRig(t)
	r.parents(old, f44Tip)
	if code := r.run(moveF44); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("protected-move-not-merge-commit", "first parent", old[:12], f44Tip[:12])
}

func TestAMergeOnTheLinesTipPassesToTheCIVerdict(t *testing.T) {
	r := newRig(t)
	r.parents(f44Tip, old)
	r.ci(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
	if code := r.run(moveF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

// Only a protected line is held to it: a ci/ branch takes the merge commit's own work, and a
// protected line created new has no tip to be the first parent of.
func TestOnlyAMoveOfAProtectedLineIsHeldToAMerge(t *testing.T) {
	r := newRig(t)
	r.parents(f44Tip)
	if code := r.run(moveCI); code != ExitOK {
		t.Fatalf("a ci/ branch: exit %d: %s", code, r.text())
	}
}
