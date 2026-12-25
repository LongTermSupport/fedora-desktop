package badkitsuite

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// This repository's own files, listed through the kit's runner from an unchecked path.
func TestListsItsOwnCheckout(t *testing.T) {
	if (proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "ls-files", "-z"}, Dir: "../.."}) == "" { // want `a suite asks git about a directory nobody checked`
		t.Fatal()
	}
}
