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
// command, a comparison of a program with git, git as an ordinary string argument and a test file:
// clean. The seam package itself names git freely. In the main module a gate that asks gitx's Git its
// questions and never for the top level is red, one that asks for it is clean, and so is a package
// that is no gate.
func TestQAGitTree(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "qagittree")
	analysistest.Run(t, root, QAGitTree, "fix/qa/badgit", "fix/qa/goodgit", "fix/qa/internal/gittree", "fix/outside",
		"fix/bad/internal/checkoutgate", "fix/good/internal/checkoutgate")
}
