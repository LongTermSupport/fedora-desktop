package sttrules

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func TestProcMarksReadOnlyTheLinesOfThisRule(t *testing.T) {
	text := strings.Join([]string{
		"# ruleid: proc-read-ends-with-process",
		"a",
		"# ruleid: walk-opens-non-regular-file, proc-read-ends-with-process",
		"b",
		"# ruleid: walk-opens-non-regular-file",
		"c",
		"# ok: proc-read-ends-with-process",
		"d",
		"    # todook: proc-read-ends-with-process",
		"e",
	}, "\n")
	got := readProcMarks(text)
	if !got.must[2] || !got.must[4] || len(got.must) != 2 {
		t.Fatalf("must %v", got.must)
	}
	if !got.may[10] || len(got.may) != 1 {
		t.Fatalf("may %v", got.may)
	}
}

func judgeGate(t *testing.T, root string) *gate {
	t.Helper()
	return &gate{spec: WalkOpen, env: Env{Runner: proc.OS{}, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}, root: root}
}

func judged(t *testing.T, source string) []int {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "case.py"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := judgeGate(t, root).runProcJudge(context.Background(), []string{"case.py"})
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, f := range found {
		lines = append(lines, f.line)
	}
	slices.Sort(lines)
	return lines
}

const (
	unhandled = "from pathlib import Path\n\n\ndef f(pid):\n    return Path(f\"/proc/{pid}/stat\").read_text()\n"
	handled   = "from pathlib import Path\n\n\ndef f(pid):\n    try:\n        return Path(f\"/proc/{pid}/stat\").read_text()\n    except (FileNotFoundError, ProcessLookupError):\n        return None\n"
	oneEnd    = "from pathlib import Path\n\n\ndef f(pid):\n    try:\n        return Path(f\"/proc/{pid}/stat\").read_text()\n    except FileNotFoundError:\n        return None\n"
	oneTuple  = "from pathlib import Path\n\nGONE = (FileNotFoundError, ProcessLookupError)\n\n\ndef f(pid):\n    try:\n        return Path(f\"/proc/{pid}/stat\").read_text()\n    except GONE:\n        return None\n"
)

func TestTheJudgeReportsAReadWithNoAnswerAndOnlyThat(t *testing.T) {
	if got := judged(t, unhandled); !slices.Equal(got, []int{5}) {
		t.Fatalf("unhandled: %v", got)
	}
	if got := judged(t, oneEnd); !slices.Equal(got, []int{6}) {
		t.Fatalf("one end: %v", got)
	}
	for name, src := range map[string]string{"both": handled, "a held tuple": oneTuple} {
		if got := judged(t, src); len(got) != 0 {
			t.Fatalf("%s: %v", name, got)
		}
	}
}

func TestAFileThatIsNotPythonIsAnErrorNotAPass(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "bad.py"), []byte("def (:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := judgeGate(t, root).runProcJudge(context.Background(), []string{"bad.py"})
	if err == nil || !strings.Contains(err.Error(), "bad.py") {
		t.Fatalf("error %v", err)
	}
}

// planted runs the gate's judge as a script that is not the real one. It sets the package's
// procJudge and puts it back when the test ends, so no test that uses it may run in parallel.
func planted(t *testing.T, script string) error {
	t.Helper()
	saved := procJudge
	procJudge = script
	t.Cleanup(func() { procJudge = saved })
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "case.py"), []byte("pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := judgeGate(t, root).runProcJudge(context.Background(), []string{"case.py"})
	return err
}

func TestALineThatIsNeitherAFindingNorAnErrorIsRefused(t *testing.T) {
	err := planted(t, "print('all fine')\n")
	if err == nil || !strings.Contains(err.Error(), "neither a finding nor an error") {
		t.Fatalf("error %v", err)
	}
}

func TestAJudgeThatExitsNonZeroIsAnErrorWithItsStderr(t *testing.T) {
	err := planted(t, "import sys\nsys.stderr.write('boom')\nsys.exit(3)\n")
	if err == nil || !strings.Contains(err.Error(), "exited 3") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error %v", err)
	}
}

type brokenRunner struct{}

func (brokenRunner) Run(context.Context, proc.Cmd) (proc.Result, error) {
	return proc.Result{}, errors.New("executable file not found")
}

func TestAMissingPythonIsAnErrorNotAPass(t *testing.T) {
	g := judgeGate(t, t.TempDir())
	g.env.Runner = brokenRunner{}
	_, err := g.runProcJudge(context.Background(), []string{"case.py"})
	if err == nil || !strings.Contains(err.Error(), "python3") {
		t.Fatalf("error %v", err)
	}
}
