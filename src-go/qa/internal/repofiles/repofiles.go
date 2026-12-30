// Package repofiles binds the kit's discovery (qakit/discovery) to this repository: where the table
// of ungated trees lives, and the lists only this repository has (its playbooks, its helper tests and
// its plan folders' own tests). A gate asks List for its files; qa-discovery prints the same lists.
package repofiles

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qatrees"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/discovery"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// extraUsage describes the lists of extra, one per list.
const extraUsage = `  tracked-playbooks   tracked .yml/.yaml files under playbooks/; repository-relative
  tracked-helper-tests  tracked tests/helpers/**/test_*.py; repository-relative
  tracked-plan-tests  tracked CLAUDE/Plan/<NNNNN>-*/**/test_*.py (not Completed/); repository-
                      relative; may be empty
`

// extra is the lists only this repository has.
func extra() map[string]discovery.Listing {
	return map[string]discovery.Listing{
		"tracked-playbooks":    {What: "tracked playbooks", Keep: discovery.FileUnder("playbooks/", isYAML)},
		"tracked-helper-tests": {What: "tracked helper test modules", Keep: discovery.FileUnder("tests/helpers/", isTestModule)},
		"tracked-plan-tests": {What: "tracked plan test modules", MayBeEmpty: true, Keep: func(f discovery.Finder, rel string) (bool, error) {
			if !IsPlanTest(rel) {
				return false, nil
			}
			return f.Regular(rel, true)
		}},
	}
}

// planDir holds the plan folders, relative to the root.
const planDir = "CLAUDE/Plan"

// ActivePlan is the name of an active plan folder: digits, a dash and more. Completed/ (frozen
// history) and the plan tooling at the top of CLAUDE/Plan do not match.
var ActivePlan = regexp.MustCompile(`^[0-9]+-.`)

// IsPlanTest is whether a repository-relative path names a plan folder's own test module: a
// test_*.py anywhere under an active plan folder.
func IsPlanTest(rel string) bool {
	rest, under := strings.CutPrefix(rel, planDir+"/")
	if !under {
		return false
	}
	folder, inside, nested := strings.Cut(rest, "/")
	if !nested || !ActivePlan.MatchString(folder) {
		return false
	}
	return isTestModule(path.Base(inside))
}

// isTestModule is whether a base name is a unittest module's: test_*.py.
func isTestModule(base string) bool {
	return strings.HasPrefix(base, "test_") && path.Ext(base) == ".py"
}

func isYAML(base string) bool {
	return path.Ext(base) == ".yml" || path.Ext(base) == ".yaml"
}

// Env is the kit's discovery over this repository's table and lists.
func Env(stdout, stderr io.Writer, cwd string, runner proc.Runner) discovery.Env {
	return discovery.Env{
		Stdout: stdout, Stderr: stderr, Cwd: cwd, Runner: runner,
		TreesFile: qatrees.File, Extra: extra(), ExtraUsage: extraUsage,
	}
}

// List is one list of the repository at root (resolved, as rootpath gives it), its paths relative
// to the root whatever form the list prints. The error is discovery's own words.
func List(runner proc.Runner, root, name string) ([]string, error) {
	var stdout, stderr bytes.Buffer
	if code := discovery.Main([]string{"--root", root, name}, Env(&stdout, &stderr, root, runner)); code != discovery.ExitOK {
		return nil, errors.New(strings.TrimPrefix(strings.TrimSpace(stderr.String()), "ERROR: "))
	}
	var rels []string
	for file := range strings.SplitSeq(stdout.String(), "\x00") {
		if file == "" {
			continue
		}
		rel, under := strings.CutPrefix(file, root+"/")
		if !under && path.IsAbs(file) {
			return nil, fmt.Errorf("discovery named %s outside the repository root", file)
		}
		rels = append(rels, rel)
	}
	return rels, nil
}
