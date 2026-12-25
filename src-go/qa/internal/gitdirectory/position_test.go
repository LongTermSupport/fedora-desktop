package gitdirectory

import (
	"testing"
)

// The forms a review fed to the judge by reading: git found where it runs, and the words of
// another command left alone.

func TestJudgeFindsGitBehindTheCommandsThatRunIt(t *testing.T) {
	for name, script := range map[string]string{
		"sudo by its path":        `/usr/bin/sudo -u x git -C "$dir" status`,
		"sudo, bare":              `sudo git fetch`,
		"timeout with a duration": `timeout -k 5 30 git fetch`,
		"runuser":                 `runuser -u x -- git fetch`,
		"env with a variable":     `env LC_ALL=C git fetch`,
		"nohup":                   `nohup git fetch`,
		"xargs":                   `xargs -r -n 1 git -C "$dir" add`,
		"find":                    `find . -name x -exec git add {} \;`,
		"a shell's command":       `bash -c 'cd "$1" && git fetch' _ "$dir"`,
		"a shell under sudo":      `sudo -u x bash -c "git -C /x fetch"`,
		"an array that is git":    "GIT=(git -c a=b)\n\"${GIT[@]}\" fetch",
		"an array with a runner":  "GIT=(sudo -u x git)\n\"${GIT[@]}\" fetch",
	} {
		if got := judge(t, script); len(got) != 1 {
			t.Errorf("%s: %d findings, want 1: %v", name, len(got), got)
		}
	}
}

func TestJudgeLeavesTheWordsOfAnotherCommandAlone(t *testing.T) {
	for name, script := range map[string]string{
		"a package":               `sudo dnf install git curl`,
		"a package, then option":  `sudo dnf install git -y`,
		"a list of packages":      `pkgs=(git curl)`,
		"a list with git second":  `pkgs=(curl git)`,
		"found by command":        `command -v git`,
		"no index":                `git diff --no-index a b`,
		"the machine's lfs":       `git lfs install --system`,
		"an address without ://":  `git ls-remote git@example.com:x/y.git`,
		"an array that names one": "GIT=(git --git-dir=\"$g\")\n\"${GIT[@]}\" fetch",
	} {
		if got := judge(t, script); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestJudgeReadsAnExportedVariableUntilItsListEnds(t *testing.T) {
	for name, c := range map[string]struct {
		script string
		want   int
	}{
		"ceiling, then git":         {"export GIT_CEILING_DIRECTORIES=/x\ngit -C \"$dir\" log", 0},
		"git dir, then git":         {"export GIT_DIR=/x/.git\ngit log", 0},
		"into a block below":        {"export GIT_DIR=/x/.git\nif a; then\ngit log\nfi", 0},
		"git before it":             {"git log\nexport GIT_DIR=/x/.git", 1},
		"in one branch only":        {"if a; then\nexport GIT_DIR=/x/.git\nfi\ngit log", 1},
		"in another function":       {"f() {\nexport GIT_DIR=/x/.git\n}\ngit log", 1},
		"dropped again":             {"export GIT_DIR=/x/.git\nunset GIT_DIR\ngit log", 1},
		"another variable":          {"export GIT_PAGER=cat\ngit log", 1},
		"named and given no value":  {"export GIT_DIR\ngit log", 1},
		"in the same function":      {"f() {\nexport GIT_DIR=/x/.git\ngit log\n}", 0},
		"in a subshell, then after": {"(\nexport GIT_DIR=/x/.git\n)\ngit log", 1},
	} {
		if got := judge(t, c.script); len(got) != c.want {
			t.Errorf("%s: %d findings, want %d: %v", name, len(got), c.want, got)
		}
	}
}

func TestADirectoryIsClearedOnlyByWhatRanBefore(t *testing.T) {
	for name, c := range map[string]struct {
		script string
		want   int
	}{
		"cloned later":            {"git -C \"$dir\" log\ngit clone \"$url\" \"$dir\"", 1},
		"checked later":           {"git -C \"$top\" log\ntop=$(checked_top x)", 1},
		"made in another, before": {"f() {\ngit -C \"$dir\" log\n}\ng() {\ngit init \"$dir\"\nf\n}", 0},
		"made in the same, later": {"f() {\ngit -C \"$dir\" log\ngit init \"$dir\"\n}", 1},
	} {
		if got := judge(t, c.script); len(got) != c.want {
			t.Errorf("%s: %d findings, want %d: %v", name, len(got), c.want, got)
		}
	}
}

func TestAHereFunctionExcusesOnlyThePersonsOwnDirectory(t *testing.T) {
	for name, c := range map[string]struct {
		script string
		want   int
	}{
		"elsewhere inside it":    {`git_here() { git -C "$1" log; }`, 1},
		"after a cd inside it":   {`git_here() { cd "$1" && git log; }`, 1},
		"called with elsewhere":  {"git_here() { command git \"$@\"; }\ngit_here -C \"$dir\" log", 1},
		"as an account, there":   {"git_here_as() { x \"$@\"; }\ngit_here_as work -C \"$dir\" log", 1},
		"as an account, here":    {"git_here_as() { x \"$@\"; }\ngit_here_as work log", 0},
		"here, naming its own":   {`git_here() { git --git-dir="$1" log; }`, 0},
		"a name that only looks": {`git_here_too() { git log; }`, 1},
	} {
		if got := judge(t, c.script); len(got) != c.want {
			t.Errorf("%s: %d findings, want %d: %v", name, len(got), c.want, got)
		}
	}
}

func TestAskedNamesTheDirectoriesACommandChecks(t *testing.T) {
	got := Asked(parsed(t, "git -C \"$dir\" rev-parse --show-prefix\ngit -C \"$two\" log\ngit rev-parse --show-toplevel"))
	if len(got) != 1 || got[0] != "${dir}" {
		t.Fatalf("%q", got)
	}
}
