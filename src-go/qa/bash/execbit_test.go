package bash

import (
	"strings"
	"testing"
)

// X1: a shell script under scripts/ or .github/ whose first line is a shebang is run by path, so
// git must record it executable (100755); one that is only sourced has no shebang and is not
// judged. Issue #690: a script committed 100644 passed every local gate and died in CI with
// "Permission denied".
const shebang = "#!/usr/bin/env bash\n:\n"

func TestAScriptWithAShebangUnderScriptsMustBeExecutable(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/fetch.bash": shebang})
	w.run.modes = map[string]string{"scripts/fetch.bash": "100644"}
	got := w.main()
	expect(t, got, ExitFailed)
	mustContain(t, "stdout", got.stdout, "scripts/fetch.bash", "100644", "100755", "git update-index --chmod=+x")
	rep := w.report()
	if rep.Status != "fail" || len(rep.Failures) != 1 || rep.Failures[0].File != "scripts/fetch.bash" ||
		!strings.Contains(rep.Failures[0].Error, "mode 100644") {
		t.Fatalf("report %+v", rep)
	}
}

func TestAnExecutableScriptPasses(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/fetch.bash": shebang})
	expect(t, w.main(), ExitOK)
}

func TestAWorkflowScriptIsJudgedToo(t *testing.T) {
	w := newWorld(t, map[string]string{".github/ci.bash": shebang})
	w.run.modes = map[string]string{".github/ci.bash": "100644"}
	expect(t, w.main(), ExitFailed)
}

func TestASourcedLibraryWithNoShebangNeedsNoBit(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/lib/helpers.bash": "# sourced\nfoo() { :; }\n"})
	w.run.modes = map[string]string{"scripts/lib/helpers.bash": "100644"}
	expect(t, w.main(), ExitOK)
}

func TestAScriptOutsideScriptsAndWorkflowsIsNotJudged(t *testing.T) {
	w := newWorld(t, map[string]string{"tests/fixture.bash": shebang})
	w.run.modes = map[string]string{"tests/fixture.bash": "100644"}
	expect(t, w.main(), ExitOK)
}

// The per-file run qa-changed makes (S20) judges the mode too, so a commit of a 100644 script
// is refused before CI sees it.
func TestTheDirectivesRunJudgesTheModeOfTheNamedFiles(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/fetch.bash": shebang})
	w.run.modes = map[string]string{"scripts/fetch.bash": "100644"}
	got := w.main("--directives", "scripts/fetch.bash")
	expect(t, got, ExitFailed)
	mustContain(t, "stdout", got.stdout, "✗ mode: scripts/fetch.bash", "git update-index --chmod=+x")
}

func TestASymlinkIsNotAScriptWhoseBitCanBeSet(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/link.bash": shebang})
	w.run.modes = map[string]string{"scripts/link.bash": "120000"}
	expect(t, w.main(), ExitOK)
}

func TestAnUntrackedScriptHasNoModeToJudge(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/new.bash": shebang})
	w.run.modes = map[string]string{"scripts/new.bash": "untracked"}
	expect(t, w.main(), ExitOK)
}
