package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A QA gate that asks git about the root it was given without first checking that the root is the
// top level of the work tree git finds there (issue #752: run in a copy of a commit placed inside
// another checkout, qa-bash-limits named the enclosing checkout's HEAD as having no allowlist and
// qa-ansible found no playbook, because git answered for the enclosing checkout). The fixtures are
// an argv slice that starts with git, the same built by append, a named constant for the program,
// and git handed as the program to a runner that takes its arguments after it: red; the seam's own
// command, a comparison of a program with git, git as an ordinary string argument and the argv a
// test expects a fake to see: clean. The seam package itself names git freely. A suite of either
// module that asks the real git about a directory nobody checked is red; one that opens it first,
// or that makes a repository of its own, is clean. In the main module a package that asks gitx's
// Git, itself or through an interface, about a directory and never calls hostgit.CheckTop is red, also
// when it asks for the top level and compares nothing; one that calls it, one that asks a remote and
// the prompt's are clean.
func TestQAGitTree(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "qagittree")
	analysistest.Run(t, root, QAGitTree, "fix/qa/badgit", "fix/qa/goodgit", "fix/qa/internal/gittree", "fix/outside",
		"fix/bad/internal/checkoutgate", "fix/good/internal/checkoutgate", "fix/qa/badsuite",
		"fix/bad/internal/units", "fix/good/internal/units", "fix/bad/internal/release", "fix/good/internal/release",
		"fix/internal/promptgit", "fix/internal/hostgit")
}
