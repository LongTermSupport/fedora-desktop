package badsuite

import (
	"testing"

	"fix/qa/internal/proc"
)

// The originating suites' shape: this repository's own files, listed from a path worked out from
// the test's directory.
func TestListsItsOwnCheckout(t *testing.T) {
	if (proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "ls-files", "-z"}, Dir: "../.."}) == "" { // want `a suite asks git about a directory nobody checked`
		t.Fatal()
	}
}

// Taking the top level git names from the working directory is the same question.
func TestTakesTheTopLevel(t *testing.T) {
	if (proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "-C", "..", "-c", "a=b", "rev-parse", "--show-toplevel"}}) == "" { // want `a suite asks git about a directory nobody checked`
		t.Fatal()
	}
}
