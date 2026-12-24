package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/semgrepreport"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/rules"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
)

// exitCannotRun is the exit of a run that judged nothing.
const exitCannotRun = 2

// diagnostic is one finding as go vet -json writes it.
type diagnostic struct {
	Posn    string `json:"posn"`
	Message string `json:"message"`
}

// reportOver runs go vet with self as its tool over both modules of the checkout at root and
// prints one report line per finding. A finding is no failure; a run that breaks is.
func reportOver(ctx context.Context, runner proc.Runner, self, root string, stdout, stderr io.Writer) int {
	out, errOut := emit.New(stdout), emit.New(stderr)
	return emit.Finish(out, errOut, reportModules(ctx, runner, self, root, out, errOut), exitCannotRun)
}

func reportModules(ctx context.Context, runner proc.Runner, self, root string, out, errOut *emit.Emitter) int {
	for _, module := range []string{"src-go", "src-go/qa"} {
		lines, err := vetModule(ctx, runner, self, root, module)
		if err != nil {
			errOut.Line(fmt.Sprintf("ERROR: the reporting rules did not run over %s: %v", module, err))
			return exitCannotRun
		}
		for _, line := range lines {
			out.Line(line)
		}
	}
	return 0
}

func vetModule(ctx context.Context, runner proc.Runner, self, root, module string) ([]string, error) {
	res, err := runner.Run(ctx, proc.Cmd{Argv: []string{"go", "vet", "-vettool=" + self, "-json", "./..."}, Dir: filepath.Join(root, module)})
	if err != nil {
		return nil, fmt.Errorf("go vet: %w", err)
	}
	if res.TimedOut || res.Leftover || res.Code != 0 {
		return nil, fmt.Errorf("go vet: exit %d, timed out %t, left a process %t\n%s", res.Code, res.TimedOut, res.Leftover, res.Stderr)
	}
	return reportLines(root, res.Stdout)
}

// reportLines reads go vet -json's answer: one object per package, each under a "# package" line in
// some Go versions. An analyzer that failed is an object with an "error" there, and vet exits 0.
func reportLines(root, answer string) ([]string, error) {
	var objects strings.Builder
	for line := range strings.Lines(answer) {
		if !strings.HasPrefix(line, "#") {
			objects.WriteString(line)
		}
	}
	var lines []string
	decoder := json.NewDecoder(strings.NewReader(objects.String()))
	for {
		var packages map[string]map[string]json.RawMessage
		if err := decoder.Decode(&packages); errors.Is(err, io.EOF) {
			return lines, nil
		} else if err != nil {
			return nil, fmt.Errorf("go vet -json: %w", err)
		}
		for _, pkg := range slices.Sorted(maps.Keys(packages)) {
			for _, rule := range slices.Sorted(maps.Keys(packages[pkg])) {
				var found []diagnostic
				if err := json.Unmarshal(packages[pkg][rule], &found); err != nil {
					return nil, fmt.Errorf("%s over %s answered %s", rule, pkg, packages[pkg][rule])
				}
				for _, d := range found {
					at := strings.TrimPrefix(d.Posn, root+"/") + ": " + strings.Join(strings.Fields(d.Message), " ")
					lines = append(lines, semgrepreport.ReportLine(rule, rules.ReportingUntil, at))
				}
			}
		}
	}
}
