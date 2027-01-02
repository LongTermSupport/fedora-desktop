package gitdirectory

import (
	"testing"
)

// The forms a review fed to the judge by reading: git found where it runs, and the words of
// another command left alone.

func TestJudgeFindsGitBehindTheCommandsThatRunIt(t *testing.T) {
	for name, script := range map[string]string{
		"sudo by its path":         `/usr/bin/sudo -u x git -C "$dir" status`,
		"sudo, bare":               `sudo git fetch`,
		"timeout with a duration":  `timeout -k 5 30 git fetch`,
		"runuser":                  `runuser -u x -- git fetch`,
		"env with a variable":      `env LC_ALL=C git fetch`,
		"nohup":                    `nohup git fetch`,
		"xargs":                    `xargs -r -n 1 git -C "$dir" add`,
		"find":                     `find . -name x -exec git add {} \;`,
		"sudo, joined options":     `sudo -Hu "$u" git pull`,
		"sudo, joined value":       `sudo -ualice git pull`,
		"su":                       `su "$u" -c 'git pull'`,
		"runuser with a command":   `runuser -u x -c 'git pull'`,
		"eval":                     `eval "git pull"`,
		"a shell with options":     `bash -euo pipefail -c 'git pull'`,
		"a shell, joined command":  `bash -lc 'git pull'`,
		"a variable that is git":   `"$git_bin" -C "$dir" log`,
		"a sort key is no address": `git ls-remote --sort=version:refname origin`,
		"a sort key of its own":    `git ls-remote --sort version:refname origin`,
		"a refspec is no address":  `git ls-remote origin a:b`,
		"a helper, any verb":       `run git -C "$d" lfs pull`,
		"a variable sudo drops":    `GIT_DIR=/x sudo git log`,
		"an export sudo drops":     "export GIT_DIR=/x\nsudo git log",
		"dropped by a login shell": `GIT_DIR=/x su - "$u" -c 'git log'`,
		"two directories":          "git init sub\ngit -C /x -C sub log",
		"a shell's command":        `bash -c 'cd "$1" && git fetch' _ "$dir"`,
		"a shell under sudo":       `sudo -u x bash -c "git -C /x fetch"`,
		"an array that is git":     "GIT=(git -c a=b)\n\"${GIT[@]}\" fetch",
		"an array with a runner":   "GIT=(sudo -u x git)\n\"${GIT[@]}\" fetch",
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
		"a search for the word":   `grep git -C 2 f`,
		"a search in a log":       `grep git -C 2 log`,
		"a helper makes it":       "run git -C \"$d\" init\ngit -C \"$d\" log",
		"named for a shell":       `GIT_DIR=/x bash -c 'git log'`,
		"bounded for eval":        `GIT_CEILING_DIRECTORIES=/x eval 'git log'`,
		"named by env, a shell":   `env GIT_DIR=/x bash -c 'git log'`,
		"named after sudo":        `sudo GIT_DIR=/x git log`,
		"kept by sudo":            `GIT_DIR=/x sudo -E git log`,
		"kept by sudo, by name":   `GIT_DIR=/x sudo --preserve-env=GIT_DIR git log`,
		"kept by su":              `GIT_DIR=/x su "$u" -c 'git log'`,
		"an address after a key":  `git ls-remote --sort version:refname git@example.com:x/y.git`,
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
		"in a loop":                 {"for d in a; do\nexport GIT_DIR=/x\ngit log\ndone", 0},
		"in a while":                {"while a; do\nexport GIT_DIR=/x\ngit log\ndone", 0},
		"in a case":                 {"case a in\na)\nexport GIT_DIR=/x\ngit log\n;;\nesac", 0},
		"joined by and":             {"export GIT_DIR=/x && git log", 0},
		"after the joined list":     {"export GIT_DIR=/x && true\ngit log", 1},
		"into a shell's command":    {"export GIT_DIR=/x\nbash -c 'git log'", 0},
		"in a subshell, then after": {"(\nexport GIT_DIR=/x/.git\n)\ngit log", 1},
	} {
		if got := judge(t, c.script); len(got) != c.want {
			t.Errorf("%s: %d findings, want %d: %v", name, len(got), c.want, got)
		}
	}
}

// An empty ceiling is none, and what takes a variable away from git leaves nothing named.
func TestAVariableWithNoValueNamesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		script string
		want   int
	}{
		"ceiling before git":          {`GIT_CEILING_DIRECTORIES= git -C "$dir" log`, 1},
		"ceiling, quoted":             {`GIT_CEILING_DIRECTORIES="" git -C "$dir" log`, 1},
		"git dir before git":          {`GIT_DIR='' git log`, 1},
		"through env":                 {`env GIT_CEILING_DIRECTORIES= git log`, 1},
		"into a shell":                {`GIT_CEILING_DIRECTORIES= bash -c 'git log'`, 1},
		"exported":                    {"export GIT_CEILING_DIRECTORIES=\ngit log", 1},
		"emptied by a later export":   {"export GIT_CEILING_DIRECTORIES=/x\nexport GIT_CEILING_DIRECTORIES=\ngit log", 1},
		"emptied by an assignment":    {"export GIT_CEILING_DIRECTORIES=/x\nGIT_CEILING_DIRECTORIES=\ngit log", 1},
		"emptied for one git":         {"export GIT_CEILING_DIRECTORIES=/x\nGIT_CEILING_DIRECTORIES= git log\ngit fetch", 1},
		"emptied by env":              {`GIT_CEILING_DIRECTORIES=/x env GIT_CEILING_DIRECTORIES= git log`, 1},
		"taken away by env":           {"export GIT_DIR=/x\nenv -u GIT_DIR git log", 1},
		"taken away, joined":          {"export GIT_DIR=/x\nenv --unset=GIT_DIR git log", 1},
		"an empty environment":        {"export GIT_DIR=/x\nenv -i git log", 1},
		"given after a clean start":   {`env -i GIT_DIR=/x git log`, 0},
		"another taken away":          {"export GIT_DIR=/x\nenv -u PAGER git log", 0},
		"another emptied":             {"export GIT_DIR=/x\nGIT_PAGER= git log", 0},
		"a value known only when run": {`GIT_CEILING_DIRECTORIES="$up" git log`, 0},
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
		"made in another":         {"g() {\ngit init \"$dir\"\n}\nf() {\ngit -C \"$dir\" log\n}", 1},
		"made by the script":      {"f() {\ngit -C \"$dir\" log\n}\ngit init \"$dir\"\nf", 0},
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
		"hands on after a cd":    {"git_here() { cd /x; git \"$@\"; }\ngit_here status", 1},
		"called after a cd":      {"cd /x\ngit_here status", 1},
		"a cd in another":        {"f() { cd /x; }\ngit_here status", 0},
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
