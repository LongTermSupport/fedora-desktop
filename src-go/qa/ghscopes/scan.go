package ghscopes

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/semgrepreport"
)

// requireSemgrep is that semgrep runs at all; the reason it does not is part of the error.
func (g *gate) requireSemgrep(ctx context.Context) error {
	const hint = "semgrep not found: run ./playbooks/imports/play-python.yml (it installs the pinned semgrep; do not install it by hand)"
	res, err := g.runTool(ctx, versionTimeout, proc.Cmd{Argv: []string{"semgrep", "--version"}, Dir: g.root})
	switch {
	case err != nil:
		return fmt.Errorf("%s (%w)", hint, err)
	case res.Code != 0:
		return fmt.Errorf("%s (semgrep --version exited %d: %s)", hint, res.Code, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// proveRule runs the rule against each of its annotated fixtures. A rule edited into matching
// nothing is worse than a missing tool, so a regression here fails the run and never reports a
// clean tree. A fixture that disagrees with the rule is exit 1, a test that could not run is
// exit 2.
func (g *gate) proveRule(ctx context.Context) (ExitCode, error) {
	for _, rel := range g.spec.fixtures() {
		if code, err := g.proveAgainst(ctx, rel); err != nil {
			return code, err
		}
	}
	return ExitOK, nil
}

// proveAgainst is proveRule for one fixture.
func (g *gate) proveAgainst(ctx context.Context, rel string) (ExitCode, error) {
	fixture, err := os.ReadFile(g.path(rel))
	if err != nil {
		return ExitCannotRun, fmt.Errorf("cannot read %s: %w", rel, err)
	}
	if len(semgrepreport.Annotated(string(fixture))) == 0 {
		return ExitCannotRun, fmt.Errorf("%s marks no ruleid line; the self-test proves nothing", rel)
	}
	// The rule's paths: exclude keeps it off its own fixture, so the self-test scans a copy.
	test := semgrepreport.SelfTest{Rules: g.path(g.spec.ruleFile), Fixture: g.path(rel), Name: rel}
	err = test.Prove(func(argv []string) (proc.Result, error) {
		return g.runTool(ctx, semgrepTimeout, proc.Cmd{Argv: argv, Dir: g.root})
	})
	if fe, ok := errors.AsType[*semgrepreport.FixtureError](err); ok {
		return ExitFailed, fmt.Errorf("%s failed its fixture (%s):\n    %s", g.spec.ruleName, rel, strings.Join(fe.Problems, "\n    "))
	}
	if err != nil {
		return ExitCannotRun, err
	}
	return ExitOK, nil
}

// handOver lists what git would publish and keeps the regular files: a symlink is left out
// (semgrep refuses it, and its target is scanned in its own right or is vendored), and so are a
// file git lists that is gone from the disk and a file the trees table keeps out of every gate.
//
// A narrowed run hands over the named files instead, by the same rules, and may hand over none.
func (g *gate) handOver(ctx context.Context, within scope) ([]string, error) {
	listed := g.named
	if !g.narrowed {
		published, err := g.listPublished(ctx)
		if err != nil {
			return nil, err
		}
		listed = published
	}
	var files []string
	for _, rel := range listed {
		if rel == "" {
			continue
		}
		info, err := os.Lstat(g.path(rel))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, fmt.Errorf("cannot look at %s: %w", rel, err)
		case info.Mode().IsRegular():
			ours, scopeErr := g.wanted(within, rel)
			if scopeErr != nil {
				return nil, scopeErr
			}
			if ours {
				files = append(files, rel)
			}
		}
	}
	if !g.narrowed {
		if len(files) == 0 {
			return nil, errors.New("git named no files to scan; nothing was checked")
		}
		if err := g.requireStillScanned(files); err != nil {
			return nil, err
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

// listPublished is what git would publish.
// A root inside another checkout is refused, never listed from that checkout (issue #752).
func (g *gate) listPublished(ctx context.Context) ([]string, error) {
	treeCtx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	tree, err := gittree.Open(treeCtx, g.env.Runner, filepath.EvalSymlinks, g.root)
	if err != nil {
		return nil, fmt.Errorf("cannot list the files git would publish under .: %w", err)
	}
	res, err := g.runTool(ctx, gitTimeout, tree.Cmd("ls-files", "-z", "--cached", "--others", "--exclude-standard"))
	if err == nil && res.Code != 0 {
		err = fmt.Errorf("git exited %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	if err != nil {
		return nil, fmt.Errorf("cannot list the files git would publish under .: %w", err)
	}
	return strings.Split(res.Stdout, "\x00"), nil
}

// requireStillScanned is that the whole-tree run hands over every file the spec still scans
// inside an excluded tree: an exception for a file git does not publish, or that is gone or not a
// regular file, reads nothing and would pass unseen.
func (g *gate) requireStillScanned(files []string) error {
	for _, rel := range g.spec.stillScansFiles {
		if !slices.Contains(files, rel) {
			return fmt.Errorf("%s still scans %s, which is not a regular file git would publish", g.spec.short, rel)
		}
	}
	return nil
}

// wanted is whether a listed file is handed to semgrep. The whole-tree run hands every file the
// trees table leaves in, and semgrep drops what the rule excludes itself; a narrowed run also
// leaves out a named file no rule of the file reads, so a run named only such files scans
// nothing and passes saying so, instead of handing semgrep nothing it reads (issue #403).
func (g *gate) wanted(within scope, rel string) (bool, error) {
	if g.narrowed {
		return within.readsFile(rel)
	}
	notOurs, err := within.notOurs(rel)
	return !notOurs, err
}

// report is the part of semgrep's JSON that matters.
type semgrepReport struct {
	Results []semgrepreport.Result `json:"results"`
	Errors  []semgrepreport.Error  `json:"errors"`
	Paths   *struct {
		Scanned []string `json:"scanned"`
		Skipped []struct {
			Path string `json:"path"`
		} `json:"skipped"`
	} `json:"paths"`
}

// scan hands the files to semgrep by name, never as a directory: a directory scan applies
// semgrep's default ignore list, which skips tests/ and would hide a copy there.
func (g *gate) scan(ctx context.Context, files []string) (semgrepReport, error) {
	argv := append([]string{"semgrep", "--config", g.path(g.spec.ruleFile), "--json", "--quiet", "--metrics=off", semgrepreport.TimeoutFlag, "--max-target-bytes=0"}, files...)
	res, err := g.runTool(ctx, semgrepTimeout, proc.Cmd{Argv: argv, Dir: g.root})
	if err != nil {
		return semgrepReport{}, err
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return semgrepReport{}, exitErr
	}
	var rep semgrepReport
	switch jsonErr := json.Unmarshal([]byte(res.Stdout), &rep); {
	case jsonErr != nil:
		return semgrepReport{}, fmt.Errorf("semgrep failed (exit %d): its output is not a JSON report: %w\n%s", res.Code, jsonErr, res.Stderr)
	case rep.Paths == nil:
		return semgrepReport{}, fmt.Errorf("semgrep failed (exit %d): its report has no paths, so it cannot be told what was read\n%s", res.Code, res.Stderr)
	}
	return rep, nil
}

// judge refuses a pass over files the analyser did not read, then reports what it found.
func (g *gate) judge(files []string, excl excludes, rep semgrepReport) (ExitCode, error) {
	if len(rep.Errors) > 0 {
		lines := make([]string, 0, len(rep.Errors))
		for _, e := range rep.Errors {
			lines = append(lines, e.Describe())
		}
		return ExitCannotRun, fmt.Errorf("semgrep reported %d error(s), so those files were not fully analysed:\n%s", len(lines), indent(lines))
	}
	seen := map[string]bool{}
	var skipped []string
	for _, p := range rep.Paths.Scanned {
		seen[strings.TrimPrefix(p, "./")] = true
	}
	for _, s := range rep.Paths.Skipped {
		seen[strings.TrimPrefix(s.Path, "./")] = true
		skipped = append(skipped, strings.TrimPrefix(s.Path, "./"))
	}
	var lost []string
	for _, f := range files {
		if !seen[f] && !excl.Matches(f) {
			lost = append(lost, f)
		}
	}
	if len(lost) > 0 {
		return ExitCannotRun, fmt.Errorf("semgrep did not scan %d file(s) it was handed and did not say why it skipped them:\n%s\n  A pass reported over files the analyser never opened is not a pass", len(lost), indent(lost))
	}
	// A narrowed run whose every named file semgrep skipped with a reason has nothing to judge;
	// the whole tree always holds a file the rule reads.
	if len(rep.Paths.Scanned) == 0 && (!g.narrowed || len(skipped) == 0) {
		return ExitCannotRun, errors.New("semgrep scanned no file, so a clean result proves nothing")
	}
	if len(skipped) > 0 {
		slices.Sort(skipped)
		fmt.Fprintf(&g.stdout, "⚠ %s: %d file(s) skipped by semgrep\n%s\n", g.spec.short, len(skipped), indent(skipped))
	}
	return g.verdict(rep), nil
}

// finding is one distinct match.
type finding struct {
	path string
	line int
	rule string
}

// verdict prints the findings and the passed line.
func (g *gate) verdict(rep semgrepReport) ExitCode {
	var found []finding
	byFile := map[string]bool{}
	for _, r := range rep.Results {
		f := finding{path: strings.TrimPrefix(r.Path, "./"), line: r.Start.Line, rule: g.ruleOf(r.Rule())}
		if !slices.Contains(found, f) {
			found = append(found, f)
		}
		byFile[f.path] = true
	}
	scanned := len(rep.Paths.Scanned)
	if len(found) == 0 {
		fmt.Fprintf(&g.stdout, "passed: %d failed: 0\n", scanned)
		return ExitOK
	}
	slices.SortFunc(found, func(a, b finding) int {
		return cmp.Or(strings.Compare(a.rule, b.rule), strings.Compare(a.path, b.path), cmp.Compare(a.line, b.line))
	})
	for _, f := range found {
		fmt.Fprintf(&g.stdout, "%s:%d  %s\n", f.path, f.line, f.rule)
	}
	for _, r := range append([]ownRule{{name: g.spec.ruleName, finding: g.spec.finding}}, g.spec.ownRules...) {
		lines, files := 0, map[string]bool{}
		for _, f := range found {
			if f.rule == r.name {
				lines++
				files[f.path] = true
			}
		}
		if lines > 0 {
			fmt.Fprintf(&g.stdout, "%s: %d line(s) in %d file(s) %s. See CLAUDE/QA.md \"%s\".\n", r.name, lines, len(files), r.finding, r.name)
		}
	}
	fmt.Fprintf(&g.stdout, "passed: %d failed: %d\n", scanned-len(byFile), len(byFile))
	return ExitFailed
}

// ruleOf is the rule a finding of rule id is reported under: one of the spec's own rules by
// that id, else the spec's family rule.
func (g *gate) ruleOf(id string) string {
	for _, r := range g.spec.ownRules {
		if r.name == id {
			return id
		}
	}
	return g.spec.ruleName
}

func indent(items []string) string {
	return "    " + strings.Join(items, "\n    ")
}
