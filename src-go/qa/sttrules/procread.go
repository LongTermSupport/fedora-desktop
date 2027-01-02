package sttrules

import (
	"bufio"
	"context"
	_ "embed" // the judge's source is part of the binary
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// procRule is the rule the Python judge in procread.py answers for: it is judged on the syntax
// tree, not by semgrep, because the question (does a handler around the read take the process's
// end as an answer) is one of scope and flow.
const procRule = "proc-read-ends-with-process"

// procFixtureFile holds the cases the judge is proven against on every run.
const procFixtureFile = ".semgrep/proc-read.py"

// procJudge is the judge's source, run as `python3 -I FILE PATH...` from a private directory.
//
//go:embed procread.py
var procJudge string

// procMark is a fixture comment that marks the line after it for the rule.
var procMark = regexp.MustCompile(`^\s*# (ruleid|ok|todoruleid|todook): (.*)$`)

// procMarks is the fixture's lines the judge must report, and those it may report though it is
// known to be wrong (todook) or must not (every other line).
type procMarks struct {
	must, may map[int]bool
}

// readProcMarks reads the marks of the rule from the fixture text.
func readProcMarks(text string) procMarks {
	marks := procMarks{must: map[int]bool{}, may: map[int]bool{}}
	scan := bufio.NewScanner(strings.NewReader(text))
	scan.Buffer(nil, 1<<20)
	for n := 1; scan.Scan(); n++ {
		m := procMark.FindStringSubmatch(scan.Text())
		if m == nil || !slices.Contains(splitIDs(m[2]), procRule) {
			continue
		}
		switch m[1] {
		case "ruleid":
			marks.must[n+1] = true
		case "todoruleid", "todook":
			marks.may[n+1] = true
		}
	}
	return marks
}

func splitIDs(text string) []string {
	ids := strings.Split(text, ",")
	for i := range ids {
		ids[i] = strings.TrimSpace(ids[i])
	}
	return ids
}

// procFinding is one line the judge reported.
type procFinding struct {
	path string
	line int
}

// runProcJudge runs the judge over the files (repository-relative) and returns what it reported.
func (g *gate) runProcJudge(ctx context.Context, files []string) ([]procFinding, error) {
	dir, err := os.MkdirTemp("", g.spec.command+"-judge-")
	if err != nil {
		return nil, fmt.Errorf("cannot make a directory for the judge: %s", reason(err))
	}
	found, runErr := g.judgeIn(ctx, dir, files)
	if rmErr := os.RemoveAll(dir); rmErr != nil && runErr == nil {
		runErr = fmt.Errorf("cannot remove %s: %s", dir, reason(rmErr))
	}
	return found, runErr
}

func (g *gate) judgeIn(ctx context.Context, dir string, files []string) ([]procFinding, error) {
	script := filepath.Join(dir, "judge.py")
	if err := os.WriteFile(script, []byte(procJudge), 0o600); err != nil {
		return nil, fmt.Errorf("cannot write the judge: %s", reason(err))
	}
	res, err := g.runTool(ctx, semgrepTimeout, slices.Concat([]string{"python3", "-I", script}, files)...)
	if err != nil {
		return nil, err
	}
	var found []procFinding
	for _, line := range strings.Split(strings.TrimSpace(res.Stdout), "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "ERROR ") {
			return nil, fmt.Errorf("the %s judge could not read a file: %s", procRule, g.scrub(strings.TrimPrefix(line, "ERROR ")))
		}
		at := strings.LastIndex(line, ":")
		n, convErr := strconv.Atoi(line[at+1:])
		if at < 0 || convErr != nil {
			return nil, fmt.Errorf("the %s judge printed %q, which is neither a finding nor an error", procRule, g.scrub(line))
		}
		found = append(found, procFinding{path: line[:at], line: n})
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("the %s judge exited %d: %s", procRule, res.Code, g.scrub(strings.TrimSpace(res.Stderr)))
	}
	return found, nil
}

// proveProcJudge shows the judge still reports every marked line of its fixture and nothing else
// (bar what the fixture marks as known to be wrong), so a judge that goes quiet fails the run.
func (g *gate) proveProcJudge(ctx context.Context) error {
	data, err := os.ReadFile(g.path(procFixtureFile))
	if err != nil {
		return fmt.Errorf("cannot read %s: %s", procFixtureFile, reason(err))
	}
	marks := readProcMarks(string(data))
	if len(marks.must) == 0 {
		return fmt.Errorf("%s marks no ruleid line for %s; the self-test proves nothing for it", procFixtureFile, procRule)
	}
	found, err := g.runProcJudge(ctx, []string{procFixtureFile})
	if err != nil {
		return err
	}
	got := map[int]bool{}
	var problems []string
	for _, f := range found {
		got[f.line] = true
		if !marks.must[f.line] && !marks.may[f.line] {
			problems = append(problems, fmt.Sprintf("%s: unexpected line %d", procRule, f.line))
		}
	}
	for line := range marks.must {
		if !got[line] {
			problems = append(problems, fmt.Sprintf("%s: missed line %d", procRule, line))
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return failed("the %s judge failed its fixture %s:\n    %s", procRule, procFixtureFile, strings.Join(problems, "\n    "))
	}
	g.proved = append(g.proved, procRule)
	return nil
}
