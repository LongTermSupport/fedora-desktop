package plancoherence

import (
	"strings"
	"testing"
)

// findings judges one plan text and returns the findings.
func findings(src string) []string { return judgePlan("CLAUDE/Plan/00001-x/PLAN.md", src) }

func mustHave(t *testing.T, name string, got []string, wants ...string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("%s: %d findings, want 1: %v", name, len(got), got)
	}
	for _, want := range wants {
		if !strings.Contains(got[0], want) {
			t.Errorf("%s: %q not in %q", name, want, got[0])
		}
	}
}

func mustBeClean(t *testing.T, name string, got []string) {
	t.Helper()
	if len(got) != 0 {
		t.Errorf("%s: want no finding, got %v", name, got)
	}
}

// C1 on indented sub-checkboxes: the bad fixture is flagged, the good one is not.
func TestATickedParentWithAnOpenIndentedChildIsFlagged(t *testing.T) {
	bad := "- [x] ✅ **Task 6.5**: report\n  - [x] ✅ Subtask one\n  - [ ] ⬜ Subtask two held until later\n"
	good := "- [x] ✅ **Task 6.5**: report\n  - [x] ✅ Subtask one\n  - [x] ✅ Subtask two\n"
	mustHave(t, "bad", findings(bad), ":1:", "Task 6.5", "line 3", "Fix:")
	mustBeClean(t, "good", findings(good))
}

// C1 on task numbers: Task 3.1.2 is a child of Task 3.1 though it is not indented.
func TestATickedTaskWithAnOpenNumberedChildIsFlagged(t *testing.T) {
	bad := "- [x] ✅ **Task 3.1**: a\n- [ ] ⬜ **Task 3.1.1**: b\n- [x] ✅ **Task 3.1.2**: c\n"
	good := "- [x] ✅ **Task 3.1**: a\n- [x] ✅ **Task 3.1.1**: b\n- [ ] ⬜ **Task 3.2**: next, a sibling\n- [ ] ⬜ **Task 3.10**: not a child of 3.1\n"
	mustHave(t, "bad", findings(bad), "Task 3.1 ", "line 2")
	mustBeClean(t, "good", findings(good))
}

// An open parent with open children, and a done child under an open parent, are coherent.
func TestOnlyADoneParentWithAnOpenChildIsFlagged(t *testing.T) {
	mustBeClean(t, "open parent", findings("- [ ] ⬜ **Task 1.1**: a\n  - [ ] ⬜ one\n  - [x] ✅ two\n"))
}

// A child ends where the indent returns: a later sibling of the parent is not its child.
func TestALaterSiblingIsNotAChild(t *testing.T) {
	mustBeClean(t, "sibling", findings("- [x] ✅ **Task 1.1**: a\n  - [x] ✅ one\n- [ ] ⬜ **Task 1.2**: b\n"))
}

// C2: an open box whose body says DEFERRED is flagged; a done one, or one without the word, is not.
func TestAnOpenBoxSayingDeferredIsFlagged(t *testing.T) {
	bad := "- [ ] ⬜ **Task 7.3**: the edit.\n  DEFERRED to a later plan.\n"
	good := "- [ ] ⬜ **Task 7.3**: the edit, still to do.\n- [x] ✅ **Task 7.4**: was DEFERRED, now done.\n"
	mustHave(t, "bad", findings(bad), ":1:", "DEFERRED", "Fix:")
	mustBeClean(t, "good", findings(good))
}

// The word is matched in any case: a plan that writes "Deferred" or "deferred" parks work as much as one that shouts it.
func TestTheWordDeferredIsMatchedInAnyCase(t *testing.T) {
	for _, word := range []string{"Deferred", "deferred", "**Deferred** (needs an idle moment)"} {
		mustHave(t, word, findings("- [ ] ⬜ **Task 7.3**: the edit. "+word+" to later.\n"), ":1:", "DEFERRED")
	}
}

// The body stops at the next checkbox, a heading or an unindented line.
func TestTheBodyEndsAtTheNextBlockOfTheList(t *testing.T) {
	src := "- [ ] ⬜ **Task 1.1**: a\n  continues\n\n## Other\n\nDEFERRED in prose\n- [ ] ⬜ **Task 1.2**: b\n"
	mustBeClean(t, "prose", findings(src))
}

// Fenced code is not read, so an example task list in a plan does not count.
func TestFencedCodeIsNotRead(t *testing.T) {
	src := "```markdown\n- [x] ✅ **Task 1.1**: a\n  - [ ] ⬜ child\n- [ ] ⬜ **Task 1.2**: DEFERRED\n```\n"
	mustBeClean(t, "fence", findings(src))
}

// A box that disagrees with its icon is neither done nor open, so it raises nothing here.
func TestABoxAtOddsWithItsIconIsNeitherDoneNorOpen(t *testing.T) {
	mustBeClean(t, "odd", findings("- [x] ⬜ **Task 1.1**: a DEFERRED\n- [x] ✅ **Task 2.1**: b\n  - [ ] ✅ odd\n"))
}

// A plain ticked box and a plain open box work without icons, and an unnumbered one is named by text.
func TestBoxesWithoutIconsOrNumbersAreJudged(t *testing.T) {
	got := findings("- [x] Parent text\n  - [ ] open child\n")
	mustHave(t, "plain", got, `"Parent text"`, "line 2")
}

func TestSeveralOpenChildrenAreOneFinding(t *testing.T) {
	got := findings("- [x] ✅ **Task 1.1**: a\n  - [ ] ⬜ one\n  - [ ] ⬜ two\n")
	mustHave(t, "many", got, "lines 2, 3")
}

func TestALongTextIsTruncatedInAMessage(t *testing.T) {
	got := findings("- [x] " + strings.Repeat("long ", 30) + "\n  - [ ] open\n")
	mustHave(t, "long", got, "...")
}

// A child marked in progress, blocked or parked is a stated state, not an open box.
func TestAStatedStateChildIsNotOpen(t *testing.T) {
	mustBeClean(t, "states", findings("- [x] ✅ **Task 1.1**: a\n  - [ ] 🔄 running\n  - [ ] 🚫 HOST (owner) run\n  - [ ] ⏸️ parked\n"))
}
