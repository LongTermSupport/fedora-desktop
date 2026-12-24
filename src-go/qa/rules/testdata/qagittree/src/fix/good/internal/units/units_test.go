package units

import (
	"testing"

	"fix/internal/execx"
)

func TestTracked(t *testing.T) {
	root := "../.."
	if (execx.OS{}).Run(execx.Cmd{Name: "git", Args: []string{"-C", root, "rev-parse", "--show-toplevel"}}) != root {
		t.Fatal("not the top level")
	}
	if (execx.OS{}).Run(execx.Cmd{Name: "git", Args: []string{"-C", root, "ls-files", "-z"}}) == "" {
		t.Fatal()
	}
}
