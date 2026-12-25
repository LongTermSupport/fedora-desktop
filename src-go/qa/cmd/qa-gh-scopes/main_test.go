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
	files[".semgrep/gh-scopes.yml"] = projectFile(t, ".semgrep/gh-scopes.yml")
	files[".semgrep/gh-scopes.fixture"] = projectFile(t, ".semgrep/gh-scopes.fixture")
	files["scripts/qa-trees.tsv"] = projectFile(t, "scripts/qa-trees.tsv")
	// The files inside .claude/ccy the gate still reads: its whole-tree run requires them.
	for _, rel := range ghscopes.GHScopes.StillScannedFiles() {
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
	code := ghscopes.Main([]string{"--root", root}, ghscopes.Env{Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}})
	return code, stdout.String(), stderr.String()
}

func TestTheRealEngineFindsAScopeAndPassesACleanTree(t *testing.T) {
	code, stdout, stderr := realRun(t, map[string]string{
		"docs/clean.md":  "nothing to see\n",
		"tests/leak.txt": "line one\nneeds " + "admin:" + "public_key here\n",
		// Daemon-deployed: the trees table keeps them out of every gate (qa-trees-drift).
		".claude/hooks/pre-tool-use":      "#!/bin/bash\n# needs " + "admin:" + "public_key\n",
		".claude/ccy/claude-supervise.py": "# needs " + "admin:" + "public_key\n",
	})
	if code != ghscopes.ExitFailed || !strings.Contains(stdout, "tests/leak.txt:2  gh-scope-outside-ssot") || !strings.Contains(stdout, "passed: 6 failed: 1") || strings.Contains(stdout, ".claude/") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	code, stdout, stderr = realRun(t, map[string]string{"docs/clean.md": "nothing to see\n"})
	if code != ghscopes.ExitOK || !strings.Contains(stdout, "passed: 6 failed: 0") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

// semgrep drops an excluded name at any depth, as a gitignore pattern does, so the gate must not
// expect a nested copy to be scanned. The seventh file is the nested scopes file, which only
// owner-question-number reads.
func TestTheRealEngineDropsExcludedNamesAtAnyDepth(t *testing.T) {
	leak := "needs " + "admin:" + "public_key\n"
	code, stdout, stderr := realRun(t, map[string]string{
		"docs/clean.md":                       "nothing to see\n",
		"sub/vars/github-required-scopes.yml": leak,
		"x/CLAUDE/Plan/deep.md":               leak,
	})
	if code != ghscopes.ExitOK || !strings.Contains(stdout, "passed: 7 failed: 0") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

// owner-question-number leaves out one exact file, the hooks daemon's own record: the same number in
// a file beside it, or in one of the same name elsewhere, is refused.
func TestTheRealEngineLeavesOutOnlyTheDaemonsRecordOfRemovedBranches(t *testing.T) {
	cited := "see Q" + "901\n"
	code, stdout, stderr := realRun(t, map[string]string{
		".claude/branch-removals.jsonl":   cited,
		".claude/branch-removals-2.jsonl": cited,
		"x/.claude/branch-removals.jsonl": cited,
	})
	if code != ghscopes.ExitFailed || strings.Contains(stdout, "\n.claude/branch-removals.jsonl:") || strings.HasPrefix(stdout, ".claude/branch-removals.jsonl:") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	for _, want := range []string{".claude/branch-removals-2.jsonl:1  ", "x/.claude/branch-removals.jsonl:1  "} {
		if !strings.Contains(stdout, want+"owner-question-number\n") {
			t.Errorf("no finding at %s\n%s", want, stdout)
		}
	}
}

// This project's own files inside .claude/ccy are read although scripts/qa-trees.tsv keeps the
// rest of that tree out (issues #408 and #412): a finding in each is reported, and the
// daemon-deployed supervisor's is not.
func TestTheRealEngineReadsTheCCYProjectFiles(t *testing.T) {
	ccy := ghscopes.GHScopes.StillScannedFiles()
	if !slices.Contains(ccy, ".claude/ccy/ccy.env") {
		t.Fatalf("the gate does not still scan the ccy config: %v", ccy)
	}
	files := map[string]string{".claude/ccy/claude-supervise.py": "line one\nneeds " + "admin:" + "public_key here\n"}
	for _, rel := range ccy {
		files[rel] = "line one\nneeds " + "admin:" + "public_key here\n"
	}
	code, stdout, stderr := realRun(t, files)
	if code != ghscopes.ExitFailed || strings.Contains(stdout, "claude-supervise") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	for _, rel := range ccy {
		if !strings.Contains(stdout, rel+":2  gh-scope-outside-ssot") {
			t.Errorf("%s was not read:\n%s", rel, stdout)
		}
	}
}
