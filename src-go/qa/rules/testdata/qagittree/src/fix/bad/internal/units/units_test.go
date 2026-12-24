package units

import (
	"testing"

	"fix/internal/execx"
)

func TestTracked(t *testing.T) {
	if (execx.OS{}).Run(execx.Cmd{Name: "git", Args: []string{"-C", "../..", "ls-files", "-z"}}) == "" { // want `a suite asks git about a directory nobody checked`
		t.Fatal()
	}
}
