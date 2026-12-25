package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/patterns"
)

// projectFile reads a file of the real repository (the rules and their fixture) by its path from
// this package.
func projectFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// realOutcome is what one run over a real work tree produced.
type realOutcome struct {
	code   patterns.ExitCode
	stdout string
	report string
}

// realRun runs the gate with the real git and semgrep over a work tree holding the project's own
// rules and fixture plus files.
func realRun(t *testing.T, files map[string]string) realOutcome {
	t.Helper()
	root := t.TempDir()
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: root})
	if err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	all := map[string]string{
		"scripts/qa-trees.tsv":               "shell\t.semgrep\n",
		"scripts/patterns-partial.allowlist": "# none\n",
		".semgrep/bash-conventions.yml":      projectFile(t, ".semgrep/bash-conventions.yml"),
		".semgrep/bash-conventions.bash":     projectFile(t, ".semgrep/bash-conventions.bash"),
	}
	maps.Copy(all, files)
	for rel, text := range all {
		path := filepath.Join(root, rel)
		if mkErr := os.MkdirAll(filepath.Dir(path), 0o750); mkErr != nil {
			t.Fatal(mkErr)
		}
		if wrErr := os.WriteFile(path, []byte(text), 0o600); wrErr != nil {
			t.Fatal(wrErr)
		}
	}
	reportPath := filepath.Join(t.TempDir(), "report.json")
	var stdout, stderr bytes.Buffer
	env := patterns.Env{
		Getenv: func(k string) string {
			if k == "QA_JSON_OUT" {
				return reportPath
			}
			return ""
		},
		Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}, TempDir: t.TempDir(), WriteFile: cmdmain.WriteReportPrivate,
	}
	code := patterns.Main([]string{"--root", root}, env)
	if code == patterns.ExitCannotRun {
		t.Fatalf("the run could not complete:\n%s", stderr.String())
	}
	report, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout.String(), root) || strings.Contains(string(report), root) {
		t.Fatalf("the checkout path is in the output or the report:\n%s\n%s", stdout.String(), report)
	}
	return realOutcome{code: code, stdout: stdout.String(), report: string(report)}
}

// P11, P15: the rule id printed and reported is the bare id from the rules file.
func TestRealSemgrepReportsBareRuleIds(t *testing.T) {
	got := realRun(t, map[string]string{"scripts/bad.bash": "#!/usr/bin/bash\nfalse || echo oops\n"})
	if got.code != patterns.ExitFailed {
		t.Fatalf("exit %d\n%s", got.code, got.stdout)
	}
	if !strings.Contains(got.stdout, "\n  ✗ scripts/bad.bash\n    bash-error-hiding-pipe-echo:2 Error hiding: '|| echo' swallows") {
		t.Fatalf("stdout:\n%s", got.stdout)
	}
	if !strings.Contains(got.report, `"error": "bash-error-hiding-pipe-echo:2 Error hiding: `) {
		t.Fatalf("report:\n%s", got.report)
	}
}

// P10: a CRLF script is matched by the rules that anchor on the end of the line.
func TestRealSemgrepMatchesDollarAnchoredRulesInACRLFScript(t *testing.T) {
	script := "#!/usr/bin/bash\r\ncmd || true\r\nx=$(cmd 2>/dev/null)\r\n"
	got := realRun(t, map[string]string{"scripts/crlf.bash": script})
	if got.code != patterns.ExitFailed {
		t.Fatalf("exit %d\n%s", got.code, got.stdout)
	}
	for _, want := range []string{"    bash-error-hiding-or-true:2 ", "bash-capture-discards-status:3 "} {
		if !strings.Contains(got.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
}

// semgrepDefaultMaxTargetBytes is the size above which semgrep skips a file unless told otherwise
// (`--max-target-bytes`, absent=1000000).
const semgrepDefaultMaxTargetBytes = 1_000_000

// P10, P11: semgrep's own ignore list and size limit do not drop a script the gate discovered.
//
// The large script is padded with comment lines, just over semgrep's default size limit: that is
// all the size filter looks at, and a comment is the cheapest bash to parse. Semgrep counts the
// parse against its per-rule timeout on the file (5 s); padding of commands took 2 to 4.5 s to
// parse on a loaded host and timed out, comments take under 0.5 s.
func TestRealSemgrepScansTestsDirectoriesAndLargeScripts(t *testing.T) {
	big := "#!/usr/bin/bash\n" + strings.Repeat("# padding to make this script larger than semgrep's default size limit\n", 14100) + "cmd || true\n"
	if len(big) <= semgrepDefaultMaxTargetBytes {
		t.Fatalf("the large script is %d bytes, not over semgrep's default limit of %d", len(big), semgrepDefaultMaxTargetBytes)
	}
	got := realRun(t, map[string]string{
		"tests/clean.bash":        "#!/usr/bin/bash\nset -e\n",
		"scripts/tests/bad.bash":  "#!/usr/bin/bash\ncmd || true\n",
		"scripts/vendor/bad.bash": "#!/usr/bin/bash\ncmd || true\n",
		"scripts/big.bash":        big,
	})
	if got.code != patterns.ExitFailed {
		t.Fatalf("exit %d\n%s", got.code, got.stdout)
	}
	for _, file := range []string{"scripts/tests/bad.bash", "scripts/vendor/bad.bash", "scripts/big.bash"} {
		if !strings.Contains(got.stdout, "  ✗ "+file+"\n") {
			t.Fatalf("%s was not scanned:\n%s", file, got.stdout)
		}
	}
}

// script-repo-in-caller-git: a script that makes a repository drops GIT_DIR and GIT_WORK_TREE
// first, and so does a plan script, where plan_init drops them. A strict-mode line in a script it
// writes later does not ask for a second one.
func TestRealSemgrepAsksAScriptToDropTheCallersGitBeforeItMakesARepository(t *testing.T) {
	const drop, create = "unset GIT_DIR GIT_WORK_TREE\n", "git -c user.name=t init -q \"$work/repo\"\n"
	const strict = "#!/usr/bin/bash\nset -uo pipefail\n"
	got := realRun(t, map[string]string{
		"scripts/test-kept.bash":     strict + create,
		"scripts/test-late.bash":     strict + create + drop,
		"scripts/test-clone.bash":    strict + "git clone -q \"$work/repo\" \"$work/copy\"\n",
		"scripts/test-worktree.bash": strict + "git -C \"$top\" worktree add -q \"$work/tree\"\n",
		"scripts/test-named.bash":    strict + "git --git-dir=\"$work/repo\" init -q\n",
		"scripts/test-quoted.bash":   strict + "git -c user.name=\"a b\" -c 'x.y=1 2' init\n",
		"scripts/test-helper.bash":   strict + "in_git \"$work/repo\" init -q\n",
		"scripts/test-function.bash": strict + "f() {\n    " + drop + "}\n" + create,
		"CLAUDE/Plan/00001-x/a.bash": strict + create,
		"CLAUDE/Plan/00001-x/b.bash": strict + "plan_init \"${BASH_SOURCE[0]}\"\n" + create,
		"scripts/test-order.bash":    strict + "unset GIT_WORK_TREE GIT_DIR\n" + create,
		"scripts/test-message.bash":  strict + "in_git \"$work/repo\" commit -qm init --allow-empty\n",
		"scripts/test-dropped.bash":  strict + drop + create + "cat > \"$work/x\" <<'X'\nset -euo pipefail\nX\n" + create,
		"scripts/test-comment.bash":  strict + "# git init -q makes a repository\n",
		"scripts/test-echo.bash":     strict + "echo \"git clone \\\"it\\\" by hand\" >&2\nprintf '%s\\n' 'git init; then again'\n",
		"scripts/test-echorun.bash":  strict + "echo \"made\"; " + create,
		"scripts/test-echosub.bash":  strict + "echo \"$(" + "git clone \"$from\" x)\"\n",
		"scripts/test-word.bash":     strict + "git --git-dir \"$work/repo\" init -q\n",
		"CLAUDE/Plan/00001-x/c.bash": strict + "plan_init() {\n    :\n}\n" + create,
	})
	for rel, line := range map[string]string{
		"scripts/test-kept": "3", "scripts/test-late": "3", "scripts/test-clone": "3", "scripts/test-worktree": "3",
		"scripts/test-named": "3", "scripts/test-quoted": "3", "scripts/test-helper": "3", "scripts/test-function": "6",
		"CLAUDE/Plan/00001-x/a": "3", "CLAUDE/Plan/00001-x/c": "6",
		"scripts/test-echorun": "3", "scripts/test-echosub": "3", "scripts/test-word": "3",
	} {
		found := regexp.MustCompile("(?m)^  ✗ " + rel + "\\.bash\n    .*script-repo-in-caller-git:" + line + " ")
		if !found.MatchString(got.stdout) {
			t.Errorf("%s was not refused at line %s:\n%s", rel, line, got.stdout)
		}
	}
	for _, rel := range []string{
		"scripts/test-dropped", "scripts/test-comment", "scripts/test-order", "scripts/test-message", "CLAUDE/Plan/00001-x/b",
		"scripts/test-echo",
	} {
		clean := regexp.MustCompile("(?m)^  ✗ " + rel + "\\.bash\n    .*script-repo-in-caller-git")
		if clean.MatchString(got.stdout) {
			t.Errorf("%s was refused:\n%s", rel, got.stdout)
		}
	}
}

// Of the plan scripts only the daemon's own CLAUDE/Plan/mkplan.bash is left out of the two checkout
// rules: a neighbour, and a file of the same name in another folder, are read.
func TestRealSemgrepLeavesOutOnlyTheDaemonsPlanHelper(t *testing.T) {
	script := "#!/usr/bin/bash\nREPO_ROOT=\"$(git rev-parse --show-toplevel)\"\ngit -C \"$REPO_ROOT\" ls-files\n"
	got := realRun(t, map[string]string{
		"CLAUDE/Plan/mkplan.bash":         script,
		"CLAUDE/Plan/mkplan-2.bash":       script,
		"CLAUDE/Plan/00001-x/mkplan.bash": script,
	})
	if strings.Contains(got.stdout, "✗ CLAUDE/Plan/mkplan.bash\n") {
		t.Errorf("the daemon's file was read:\n%s", got.stdout)
	}
	for _, rel := range []string{"CLAUDE/Plan/mkplan-2.bash", "CLAUDE/Plan/00001-x/mkplan.bash"} {
		found := regexp.MustCompile("(?m)^  ✗ " + regexp.QuoteMeta(rel) + "\n    .*plan-root-from-git:2 .*qa-suite-own-checkout-git:3 ")
		if got.code != patterns.ExitFailed || !found.MatchString(got.stdout) {
			t.Errorf("exit %d, %s was not refused by both rules:\n%s", got.code, rel, got.stdout)
		}
	}
}
