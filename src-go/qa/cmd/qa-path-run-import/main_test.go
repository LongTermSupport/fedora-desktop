package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/sttrules"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	var stdout bytes.Buffer
	env := sttrules.Env{Stdout: &stdout, Stderr: &bytes.Buffer{}, Cwd: t.TempDir(), Runner: proc.OS{}}
	if code := sttrules.PathRunImport.Main([]string{"--help"}, env); code != sttrules.ExitOK {
		t.Fatalf("--help: exit %d", code)
	}
	if !strings.HasPrefix(stdout.String(), "usage: qa-path-run-import ") {
		t.Fatalf("usage:\n%s", stdout.String())
	}
	if code := run([]string{"--help"}); code != int(sttrules.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(sttrules.ExitCannotRun) {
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

// outcome is what one run over a real work tree produced.
type outcome struct {
	code           sttrules.ExitCode
	stdout, stderr string
}

// realRun runs the gate with the real git and semgrep over a work tree holding the project's own
// rule file and fixture plus files, so the rule file semgrep reads is the one the gate ships. The
// rule's two all-ok fixtures, a library module with no __main__ block and the fixed form, are
// copied in as ordinary Python files: the engine proves a rule against one fixture per language,
// and the default scope leaves .semgrep/ out, so every run here holds them silent instead.
func realRun(t *testing.T, files map[string]string) outcome {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"scripts/qa-trees.tsv":         "shell\t.semgrep\npython\t.venv\n",
		".semgrep/path-run-import.yml": projectFile(t, ".semgrep/path-run-import.yml"),
		".semgrep/path-run-import.py":  projectFile(t, ".semgrep/path-run-import.py"),
		"tools/nomain.py":              projectFile(t, ".semgrep/path-run-import-nomain.py"),
		"tools/bootstrapped.py":        projectFile(t, ".semgrep/path-run-import-bootstrapped.py"),
	}
	maps.Copy(all, files)
	for rel, text := range all {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]string{{"git", "init", "-q"}, {"git", "add", "-A"}} {
		if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: argv, Dir: root}); err != nil || res.Code != 0 {
			t.Fatalf("%v: %v %+v", argv, err, res)
		}
	}
	var stdout, stderr bytes.Buffer
	env := sttrules.Env{Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}}
	code := sttrules.PathRunImport.Main([]string{"--root", root}, env)
	if strings.Contains(stdout.String()+stderr.String(), root) {
		t.Fatalf("the checkout path is in the output:\n%s%s", stdout.String(), stderr.String())
	}
	return outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// The issue #708 shape: a runnable file that imports this repository's own package with nothing
// put on sys.path first.
const unbootstrapped = "from helpers.play_ledger import plays\n\n\ndef main():\n    return plays\n\n\n" +
	"if __name__ == \"__main__\":\n    main()\n"

// The real semgrep, with the project's rule file, passes a library module with no __main__ block
// and a runnable file that puts the checkout root on sys.path before its own-package import.
func TestRealSemgrepPassesALibraryAndABootstrappedCommand(t *testing.T) {
	got := realRun(t, nil)
	if got.code != sttrules.ExitOK || !strings.HasSuffix(got.stdout, "passed: 2 failed: 0\n") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}

// An unbootstrapped own-package import is reported under the gate's own heading, and the clean
// files are not.
func TestRealSemgrepReportsAnUnbootstrappedImport(t *testing.T) {
	got := realRun(t, map[string]string{"tools/bad.py": unbootstrapped})
	if got.code != sttrules.ExitFailed || strings.Contains(got.stdout, "tools/nomain.py") || strings.Contains(got.stdout, "tools/bootstrapped.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, want := range []string{"tools/bad.py:1: path-run-import-unbootstrapped\n", "passed: 2 failed: 1\n"} {
		if !strings.Contains(got.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
}

// A __main__ block makes the file a command however it is spelled and wherever it stands; a test
// for another name, or a block that is only a comment, does not.
func TestRealSemgrepKnowsEverySpellingOfTheMainBlock(t *testing.T) {
	const head = "from helpers.play_ledger import plays\n\n\n"
	commands := map[string]string{
		"added":         "if __name__ == \"__ma\" + \"in__\":\n    print(plays)\n",
		"and":           "if __name__ == \"__main__\" and plays:\n    print(plays)\n",
		"comment":       "if (__name__ ==  # by path\n        \"__main__\"):\n    print(plays)\n",
		"comment-first": "if (  # by path\n    # and only then\n    __name__ == \"__main__\"\n):\n    print(plays)\n",
		"comment-name":  "if (__name__  # by path\n        == \"__main__\"):\n    print(plays)\n",
		"form-feed":     "\fif __name__ == \"__main__\":\n    print(plays)\n",
		"constant":      "MAIN = \"__main__\"\n\nif __name__ == MAIN:\n    print(plays)\n",
		"bracket":       "if (__name__ == \"__main__\"):\n    print(plays)\n",
		"bracket-lines": "if (\n    __name__ == \"__main__\"\n):\n    print(plays)\n",
		"bracket-value": "if __name__ == (\"__main__\"):\n    print(plays)\n",
		"continued":     "if \\\n  __name__ == \\\n  \"__main__\":\n    print(plays)\n",
		"else":          "if __name__ == \"__main__\":\n    print(plays)\nelse:\n    print(\"imported\")\n",
		"elif":          "if not plays:\n    print(\"none\")\nelif __name__ == \"__main__\":\n    print(plays)\n",
		"function":      "def run():\n    if __name__ == \"__main__\":\n        print(plays)\n",
		"joined":        "if __name__ == \"__ma\" \"in__\":\n    print(plays)\n",
		"nested":        "if plays:\n    if __name__ == \"__main__\":\n        print(plays)\n",
		"one-line":      "if __name__ == \"__main__\": print(plays)\n",
		"prefix":        "if __name__ == u\"__main__\":\n    print(plays)\n",
		"single":        "if __name__ == '__main__':\n    print(plays)\n",
		"spaces":        "if __name__==\"__main__\" :  # by path\n    print(plays)\n",
		"triple":        "if __name__ == \"\"\"__main__\"\"\":\n    print(plays)\n",
		"try":           "try:\n    if __name__ == \"__main__\":\n        print(plays)\nfinally:\n    print(\"done\")\n",
	}
	files := map[string]string{
		"tools/not/comment.py": head + "# if __name__ == \"__main__\":\n#     print(plays)\n",
		"tools/not/other.py":   head + "if __name__ != \"__main__\":\n    print(plays)\n",
		"tools/not/name.py":    head + "if __name__ == \"__mp_main__\":\n    print(plays)\n",
	}
	for name, block := range commands {
		files["tools/"+name+".py"] = head + block
	}
	got := realRun(t, files)
	if got.code != sttrules.ExitFailed || strings.Contains(got.stdout, "tools/not/") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for name := range commands {
		if want := "tools/" + name + ".py:1: path-run-import-unbootstrapped\n"; !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
}

// The rule edited into one its fixture disproves (the helpers package misnamed) fails its
// fixture, rather than reporting a clean tree.
func TestRealSemgrepFailsARuleItsFixtureDisproves(t *testing.T) {
	rules := strings.ReplaceAll(projectFile(t, ".semgrep/path-run-import.yml"), "^(helpers|tests)", "^(helperz|tests)")
	got := realRun(t, map[string]string{".semgrep/path-run-import.yml": rules})
	if got.code != sttrules.ExitFailed || !strings.Contains(got.stderr, ".semgrep/path-run-import.yml failed its fixture .semgrep/path-run-import.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}
