package ops

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The wait for a held play lock is a screen only when fzf is there. A look at fzf that failed
// is said and ends the apply: it never quietly takes the plain wait as if fzf were not installed.
func TestAFailedLookForFzfIsNotTakenAsNoFzfInTheLockWait(t *testing.T) {
	r := newOpsRig(t)
	r.unlookable = map[string]bool{"fzf": true}
	r.appliedBeta()
	r.holdElsewhere(t, basicNote)
	if code := r.ops.Apply(t.Context(), []string{"beta"}); code == term.ExitOK {
		t.Fatalf("exit %d: the apply went on after a failed look", code)
	}
	if !strings.Contains(r.said(), "could not look for fzf: ") {
		t.Fatalf("said %q does not say the look failed", r.said())
	}
	if strings.Contains(r.said(), "The play lock is held by") {
		t.Fatalf("said %q: the plain wait began", r.said())
	}
	if r.called(opsPlay) {
		t.Fatal("the play ran")
	}
}
