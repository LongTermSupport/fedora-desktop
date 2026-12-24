package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/ghscopes"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(ghscopes.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(ghscopes.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
}

// projectFile reads a file of the real repository by its path from this package.
func projectFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// realRun runs the gate with the real git and semgrep over a work tree holding the project's own
// rule and fixture plus files. A machine without semgrep fails here with the gate's own message.
func realRun(t *testing.T, files map[string]string) (ghscopes.ExitCode, string, string) {
	t.Helper()
	root := t.TempDir()
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: root})
	if err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	files[".semgrep/find-race.yml"] = projectFile(t, ".semgrep/find-race.yml")
	files[".semgrep/find-race.fixture"] = projectFile(t, ".semgrep/find-race.fixture")
	files["scripts/qa-trees.tsv"] = projectFile(t, "scripts/qa-trees.tsv")
	// The files inside .claude/ccy the gate still reads: its whole-tree run requires them.
	for _, rel := range ghscopes.FindRace.StillScannedFiles() {
		if _, given := files[rel]; !given {
			files[rel] = "nothing\n"
		}
	}
	for rel, text := range files {
		path := filepath.Join(root, rel)
		if mkErr := os.MkdirAll(filepath.Dir(path), 0o750); mkErr != nil {
			t.Fatal(mkErr)
		}
		if wrErr := os.WriteFile(path, []byte(text), 0o600); wrErr != nil {
			t.Fatal(wrErr)
		}
	}
	var stdout, stderr bytes.Buffer
	code := ghscopes.FindRace.Main([]string{"--root", root}, ghscopes.Env{Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}})
	return code, stdout.String(), stderr.String()
}

// negation is find's negation, kept out of the line that builds a probe so this file is not
// itself a finding of the rule it tests.
const negation = "!"

// The issue #152 probe, as the play had it, and the guarded form the play has now.
const (
	unguardedProbe = "- name: Find\n  ansible.builtin.command:\n    argv:\n      - find\n      - /store\n" +
		"      - -xdev\n      - -ignore_readdir_race\n      - \"!\"\n      - -uid\n      - \"0\"\n      - -print\n"
	guardedProbe = "- name: Find\n  ansible.builtin.command:\n    argv:\n      - find\n      - /store\n" +
		"      - -xdev\n      - -ignore_readdir_race\n      - -links\n      - \"+0\"\n      - \"(\"\n      - \"!\"\n" +
		"      - -uid\n      - \"0\"\n      - -o\n      - \"!\"\n      - -gid\n      - \"0\"\n      - \")\"\n      - -print\n"
)

func TestTheRealEngineFindsTheUnguardedProbeAndPassesTheGuardedOne(t *testing.T) {
	code, stdout, stderr := realRun(t, map[string]string{
		"tasks/clean.yml": guardedProbe,
		"tasks/probe.yml": unguardedProbe,
		"scripts/a.bash":  "find \"$d\" -ignore_readdir_race -links +0 ! -user root -print\n",
		// Daemon-deployed: the trees table keeps it out of every gate (qa-trees-drift).
		"CLAUDE/Plan/mkplan.bash": "find \"$d\" -ignore_readdir_race " + negation + " -user root -print\n",
	})
	if code != ghscopes.ExitFailed || !strings.Contains(stdout, "tasks/probe.yml:7  find-race-negated-stat-test") ||
		!strings.Contains(stdout, "tasks/probe.yml:4  find-owner-uid-only") || !strings.Contains(stdout, "passed: 7 failed: 1") || strings.Contains(stdout, "mkplan") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	code, stdout, stderr = realRun(t, map[string]string{"tasks/clean.yml": guardedProbe})
	if code != ghscopes.ExitOK || !strings.Contains(stdout, "passed: 6 failed: 0") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

// This project's own files inside .claude/ccy are read although scripts/qa-trees.tsv keeps the
// rest of that tree out (issues #408 and #412): a finding in each is reported, and the
// daemon-deployed supervisor's is not.
func TestTheRealEngineReadsTheCCYProjectFiles(t *testing.T) {
	ccy := ghscopes.FindRace.StillScannedFiles()
	if !slices.Contains(ccy, ".claude/ccy/ccy.env") {
		t.Fatalf("the gate does not still scan the ccy config: %v", ccy)
	}
	files := map[string]string{".claude/ccy/claude-supervise.py": unguardedProbe}
	for _, rel := range ccy {
		files[rel] = unguardedProbe
	}
	code, stdout, stderr := realRun(t, files)
	if code != ghscopes.ExitFailed || strings.Contains(stdout, "claude-supervise") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	for _, rel := range ccy {
		if !strings.Contains(stdout, rel+":7  find-race-negated-stat-test") {
			t.Errorf("%s was not read:\n%s", rel, stdout)
		}
	}
}
