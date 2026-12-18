package changed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/commandclass"
)

// uncoveredLinkers names each runtime linker of the class table (once) that a change to it would
// not route to the command-class check: the gate reads the linker's text, so a linker no
// routing row covers could change and leave the gate unrun (issue #616). It classifies in a plan
// of its own and leaves the session's plan as it found it.
func (s *session) uncoveredLinkers(ctx context.Context, rows []commandclass.Row) ([]string, error) {
	kept := s.plan
	defer func() { s.plan = kept }()
	var uncovered, seen []string
	for _, row := range rows {
		if row.Runtime == "" || slices.Contains(seen, row.Runtime) {
			continue
		}
		seen = append(seen, row.Runtime)
		linker := row.Linker()
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(ctx, collected{existing: []string{linker}}); err != nil {
			return nil, err
		}
		if s.plan.checks["command-class"] == nil {
			uncovered = append(uncovered, linker)
		}
	}
	return uncovered, nil
}

// commandClassRun is runCommandClass, set in init: the check table names it, and classifying a
// file reads the check table, so naming the function there directly is an initialization cycle.
var commandClassRun func(context.Context, *session, *checkPlan) (checkResult, error)

func init() { commandClassRun = runCommandClass }

// runCommandClass judges the class table's linkers against the routing, then runs the gate: the
// table is routed here whenever it changes, so a new row's uncovered linker fails this run.
func runCommandClass(ctx context.Context, s *session, _ *checkPlan) (checkResult, error) {
	text, err := os.ReadFile(filepath.Join(s.root, commandclass.TablePath))
	if errors.Is(err, fs.ErrNotExist) {
		// No table to judge here: the gate itself says so, and fails.
		return runCommandClassOver(ctx, s, nil)
	}
	if err != nil {
		return checkResult{}, fmt.Errorf("cannot read %s: %w", commandclass.TablePath, err)
	}
	rows, err := commandclass.Parse(string(text))
	if err != nil {
		return checkResult{}, err
	}
	return runCommandClassOver(ctx, s, rows)
}

func runCommandClassOver(ctx context.Context, s *session, rows []commandclass.Row) (checkResult, error) {
	uncovered, err := s.uncoveredLinkers(ctx, rows)
	if err != nil {
		return checkResult{}, err
	}
	if len(uncovered) > 0 {
		return checkResult{code: 1, output: "command-class: " + strings.Join(uncovered, ", ") +
			" links a command in " + commandclass.TablePath + " at run time, but a change to it does not run this check: add it to a command-class row of scripts/qa-routing.tsv\n"}, nil
	}
	return s.script(ctx, nil, "qa-command-class.bash")
}
