package ccylaunch

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Issue #478, Defence Before Fix: the bash launcher asks the front beside it
// ("$SCRIPT_DIR/claude-yolo" --<flag>). Run by its source path, that sibling is the bash
// launcher itself, and a front flag the bash does not refuse starts the same launch again in
// a child, which asks again: a fork chain with no bound (the 1 Dec container OOM). So the bash
// refuses every flag the front answers, and every flag it asks the front with is one of those.

// frontRefusal is the bash launcher's refusal of the flags the Go front answers.
const frontRefusal = `is answered by the Go front, $SCRIPT_DIR/claude-yolo`

var (
	refusedFlag = regexp.MustCompile(`"\$1" = "(--[a-z0-9-]+)"`)
	frontCall   = regexp.MustCompile(`"\$SCRIPT_DIR/claude-yolo" (--[a-z0-9-]+)`)
)

// refusedFrontFlags are the flags of the launcher's `if [[ "$1" = ... ]]` block whose body is
// the front refusal.
func refusedFrontFlags(t *testing.T, launcher string) []string {
	t.Helper()
	at := strings.Index(launcher, frontRefusal)
	if at < 0 {
		t.Fatalf("the launcher has no refusal %q", frontRefusal)
	}
	start := strings.LastIndex(launcher[:at], "\nif [[ ")
	if start < 0 {
		t.Fatal("the front refusal is not inside an if [[ ... ]] block")
	}
	var flags []string
	for _, m := range refusedFlag.FindAllStringSubmatch(launcher[start:at], -1) {
		flags = append(flags, m[1])
	}
	if len(flags) == 0 {
		t.Fatal("the front refusal names no flag")
	}
	return flags
}

// frontAnswered is every flag the front answers before or instead of the bash: its own flags
// and the questions the bash asks it. --token-usage is refused by a block of its own.
func frontAnswered() []string {
	flags := slices.Collect(maps.Keys(bashQuestions))
	flags = append(flags, launchConfigFlag, buildLockFlag, stopFlag)
	slices.Sort(flags)
	return slices.Compact(flags)
}

func TestTheBashRefusesEveryFlagTheFrontAnswers(t *testing.T) {
	refused := refusedFrontFlags(t, checkoutFile(t, launcherRel))
	for _, flag := range frontAnswered() {
		if !slices.Contains(refused, flag) {
			t.Errorf("the bash launcher does not refuse %s, which the front answers: run by its source path it would ask itself again without end", flag)
		}
	}
}

func TestEveryFrontCallUsesARefusedFlag(t *testing.T) {
	refused := refusedFrontFlags(t, checkoutFile(t, launcherRel))
	files := []string{launcherRel}
	libs, err := filepath.Glob(filepath.Join(repoRoot(t), "files", "var", "local", "claude-yolo", "lib", "*.bash"))
	if err != nil {
		t.Fatal(err)
	}
	for _, lib := range libs {
		info, statErr := os.Lstat(lib)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if !info.Mode().IsRegular() {
			t.Errorf("%s is not a regular file", lib)
			continue
		}
		rel, relErr := filepath.Rel(repoRoot(t), lib)
		if relErr != nil {
			t.Fatal(relErr)
		}
		files = append(files, filepath.ToSlash(rel))
	}
	calls := 0
	for _, rel := range files {
		for _, m := range frontCall.FindAllStringSubmatch(checkoutFile(t, rel), -1) {
			calls++
			if !slices.Contains(refused, m[1]) {
				t.Errorf("%s asks the front with %s, which the bash launcher does not refuse", rel, m[1])
			}
		}
	}
	if calls == 0 {
		t.Fatal("no call of the front was found: the pattern no longer matches the launcher")
	}
}

// The belt: whatever the flag, the bash refuses to run when its sibling claude-yolo is itself,
// before its first question to the front.
func TestTheBashRefusesToBeItsOwnFront(t *testing.T) {
	launcher := checkoutFile(t, launcherRel)
	guard := strings.Index(launcher, `[ "$SCRIPT_DIR/claude-yolo" -ef "${BASH_SOURCE[0]}" ]`)
	if guard < 0 {
		t.Fatal("the launcher has no refusal to run as its own front")
	}
	first := frontCall.FindStringIndex(launcher)
	if first == nil {
		t.Fatal("no call of the front was found")
	}
	if guard > first[0] {
		t.Fatal("the refusal to run as its own front comes after the first call of the front")
	}
	if g, c := strings.Index(launcher, "\ncheck_ccy_gitignore_safety "), guard; g >= 0 && c > g {
		t.Fatal("the refusal to run as its own front comes after check_ccy_gitignore_safety, which asks the front")
	}
}
