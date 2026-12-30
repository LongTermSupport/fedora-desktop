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
	if code := sttrules.ExitCount.Main([]string{"--help"}, env); code != sttrules.ExitOK {
		t.Fatalf("--help: exit %d", code)
	}
	if !strings.HasPrefix(stdout.String(), "usage: qa-exit-count ") {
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
// rule file and fixture plus files, so the rule file semgrep reads is the one the gate ships.
func realRun(t *testing.T, files map[string]string) outcome {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"scripts/qa-trees.tsv":    "shell\t.semgrep\npython\t.venv\n",
		".semgrep/exit-count.yml": projectFile(t, ".semgrep/exit-count.yml"),
		".semgrep/exit-count.py":  projectFile(t, ".semgrep/exit-count.py"),
		"tools/good.py":           countAsCount,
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
	code := sttrules.ExitCount.Main([]string{"--root", root}, env)
	if strings.Contains(stdout.String()+stderr.String(), root) {
		t.Fatalf("the checkout path is in the output:\n%s%s", stdout.String(), stderr.String())
	}
	return outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// The Plan 00286 Task 3.2 shape (rpm handed a list, its status accepted only as 0 or 1) and the
// same call whose status is checked against the count of misses its output shows.
const (
	countAsCode = "import subprocess\n\n\ndef owned(paths):\n" +
		"    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
		"    if done.returncode not in (0, 1):\n        raise RuntimeError(done.stderr)\n"
	countAsCount = "import subprocess\n\n\ndef owned(paths, misses):\n" +
		"    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
		"    if done.stderr or done.returncode != min(misses, 254):\n        raise RuntimeError(done.stderr)\n"
)

// The real semgrep, with the project's rule file, passes the count read as a count.
func TestRealSemgrepPassesTheCountReadAsACount(t *testing.T) {
	got := realRun(t, nil)
	if got.code != sttrules.ExitOK || !strings.HasSuffix(got.stdout, "passed: 1 failed: 0\n") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}

// The count read as a code is reported under the gate's own heading, and the clean file is not.
func TestRealSemgrepReportsTheCountReadAsACode(t *testing.T) {
	got := realRun(t, map[string]string{"tools/bad.py": countAsCode})
	if got.code != sttrules.ExitFailed || strings.Contains(got.stdout, "tools/good.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, want := range []string{"tools/bad.py:6: exit-count-read-as-code\n", "passed: 1 failed: 1\n"} {
		if !strings.Contains(got.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
}

// headerPlaces are bodies of a function defined before its caller that read the status in a header.
// The rule passes over a file whose text has none of these places, so each is a file of its own.
var headerPlaces = map[string]string{
	"default":          "    def inner(answer=STATUS):\n        return answer\n    return inner\n",
	"default_below":    "    def inner(\n        answer=STATUS,\n    ):\n        return answer\n    return inner\n",
	"async_default":    "    async def inner(answer=STATUS):\n        return answer\n    return inner\n",
	"annotation":       "    def inner(answer: (STATUS)):\n        return answer\n    return inner\n",
	"returned_kind":    "    def inner() -> (STATUS):\n        return 1\n    return inner\n",
	"decorator":        "    @mark(STATUS)\n    def inner():\n        return 1\n    return inner\n",
	"class_base":       "    class Inner(mark(STATUS)):\n        pass\n    return Inner\n",
	"lambda_default":   "    return lambda answer=STATUS: answer\n",
	"for_else":         "    for name in names:\n        print(name)\n    else:\n        return STATUS\n",
	"while_else":       "    while names:\n        names.pop()\n    else:\n        return STATUS\n",
	"async_for_else":   "    async def inner():\n        async for name in names:\n            print(name)\n        else:\n            return STATUS\n    return inner\n",
	"exception_class":  "    try:\n        return mark()\n    except mark(STATUS):\n        return 1\n",
	"exception_group":  "    try:\n        return mark()\n    except* mark(STATUS):\n        print(1)\n",
	"type_alias":       "    type Inner = mark[STATUS]\n    return Inner\n",
	"type_parameter":   "    def inner[T: mark(STATUS)](given: T):\n        return given\n    return inner\n",
	"class_type_bound": "    class Inner[T: mark(STATUS)]:\n        pass\n    return Inner\n",
}

// caseGuard is the one place no rule sees: semgrep does not look inside the guard of a case.
const caseGuard = "    match names:\n        case [] if STATUS:\n            return 1\n"

// readsInHeader is a file whose first function reads, in that body, the status its second hands it.
func readsInHeader(body string) string {
	return "import subprocess\n\n\ndef read(done, names, mark):\n" + strings.ReplaceAll(body, "STATUS", "done.returncode == 1") +
		"\n\ndef caller(paths):\n    result = subprocess.run([\"rpm\", \"-q\", *paths], check=False)\n    return read(result, paths, print)\n"
}

// Every header place is reported, each in a file that holds no other.
func TestRealSemgrepReportsTheStatusReadInAnyHeader(t *testing.T) {
	files := map[string]string{"tools/case_guard.py": readsInHeader(caseGuard)}
	for name, body := range headerPlaces {
		files["tools/"+name+".py"] = readsInHeader(body)
	}
	got := realRun(t, files)
	if got.code != sttrules.ExitFailed {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for name := range headerPlaces {
		if strings.Count(got.stdout, "tools/"+name+".py:") != 1 {
			t.Errorf("%s: want one finding", name)
		}
	}
	if strings.Contains(got.stdout, "tools/case_guard.py:") {
		t.Error("the guard of a case is seen now: say so in the rule and in CLAUDE/QA.md")
	}
}

// The rule edited into one its fixture disproves (rpm's name no longer matched) fails its fixture,
// rather than reporting a clean tree.
func TestRealSemgrepFailsARuleItsFixtureDisproves(t *testing.T) {
	rules := strings.ReplaceAll(projectFile(t, ".semgrep/exit-count.yml"), "rpm(?:keys|query|verify)?", "dnf")
	got := realRun(t, map[string]string{".semgrep/exit-count.yml": rules})
	if got.code != sttrules.ExitFailed || !strings.Contains(got.stderr, ".semgrep/exit-count.yml failed its fixture .semgrep/exit-count.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}
