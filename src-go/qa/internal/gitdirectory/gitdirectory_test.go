package gitdirectory

import (
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"
)

func parsed(t *testing.T, script string) *syntax.File {
	t.Helper()
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func judge(t *testing.T, script string) []Finding {
	t.Helper()
	return Judge(parsed(t, script))
}

func TestJudgeReportsAGitWhoseDirectoryNobodyChecked(t *testing.T) {
	for name, script := range map[string]string{
		"directory option":      `git -C "$dir" status`,
		"current directory":     `git fetch origin`,
		"after cd":              "cd \"$dir\"\ngit fetch",
		"option before":         `git -c a.b=c -C "$dir" log -1`,
		"in a substitution":     `head="$(git -C "$dir" rev-parse HEAD)"`,
		"through sudo":          `sudo -u "$user" git -C "$dir" status`,
		"by its path":           `/usr/bin/git -C "$dir" status`,
		"held in an array":      `GIT=(git -C "$dir" -c a=b)`,
		"handed to a wrapper":   `probe url 2 git -C "$dir" remote get-url origin`,
		"another name was made": "git init \"$one\"\ngit -C \"$two\" status",
		"part of a made name":   "git clone \"$url\" \"$dir\"\ngit -C \"${dir%/*}\" log",
		"another substitution":  "git init \"$(one)\"\ngit -C \"$(two)\" log",
		"another function":      `git_there() { git status; }`,
		"local config":          `git config user.name x`,
		"checked elsewhere":     "top=$(checked_top x)\ngit -C \"$dir\" status",
		"handed on elsewhere":   `f() { git -C "$dir" "$@"; }`,
		"through a wrapper":     "f() { git \"$@\"; }\nf status",
		"through two wrappers":  "g() { f x \"$@\"; }\nf() { git \"$@\"; }\ng x status",
	} {
		if got := judge(t, script); len(got) != 1 {
			t.Errorf("%s: %d findings, want 1: %v", name, len(got), got)
		}
	}
}

func TestJudgeLeavesANamedOrCheckedRepositoryAlone(t *testing.T) {
	for name, script := range map[string]string{
		"names it":             `git --git-dir="$dir/.git" --work-tree="$dir" status`,
		"names it, two words":  `git --git-dir "$dir/.git" status`,
		"variable before it":   `GIT_DIR="$dir/.git" git status`,
		"ceiling":              `GIT_CEILING_DIRECTORIES="${dir%/*}" git -C "$dir" status`,
		"ceiling through env":  `env GIT_CEILING_DIRECTORIES="$up" git -C "$dir" status`,
		"asks for the top":     `git -C "$dir" rev-parse --show-prefix`,
		"clone":                `git clone "$url" "$dir"`,
		"made here":            "git init -q \"$dir\"\ngit -C \"$dir\" add .",
		"cloned here":          "git clone -q \"$url\" \"$dir\"\ngit -C \"${dir}\" log",
		"made in a part":       "git clone \"$url\" \"${dir%/*}\"\ngit -C \"${dir%/*}\" log",
		"worktree made here":   "git --git-dir=\"$g\" worktree add \"$dir\"\ngit -C \"$dir\" log",
		"given by the check":   "top=\"$(cd \"$here\" && checked_top x)\" || exit 2\ngit -C \"$top\" log",
		"the person's own":     `git_here() { command git status "$@"; }`,
		"and routed":           `git_here_routed() { git status "$@"; }`,
		"called by its name":   "git_here() { command git \"$@\"; }\ngit_here status",
		"hands on its words":   `f() { command git -c a.b=c "$@"; }`,
		"a wrapper that names": "f() { git --git-dir=\"$g\" \"$@\"; }\nf status",
		"global config":        `git config --global user.name x`,
		"config of a file":     `git config --file "$f" user.name x`,
		"version":              `git --version`,
		"an address":           `git ls-remote https://example.com/x.git`,
		"the word, no command": `echo git status`,
	} {
		if got := judge(t, script); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestJudgeNamesTheLineAndTheVerb(t *testing.T) {
	got := judge(t, "true\ntrue\ngit -C \"$dir\" fetch\n")
	if len(got) != 1 || got[0].Line != 3 || got[0].Verb != "fetch" {
		t.Fatalf("%v", got)
	}
}
