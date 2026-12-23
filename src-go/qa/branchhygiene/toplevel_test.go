package branchhygiene

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// Issue #752: a directory inside another checkout is refused, never judged by its branches.
func TestReadBranchesRefusesARootInsideAnotherCheckout(t *testing.T) {
	outer := t.TempDir()
	if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: outer}); err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	inner := filepath.Join(outer, "copy")
	if err := os.Mkdir(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	var notTop *gittree.NotTopLevelError
	if _, err := readBranches(Env{Git: proc.OS{}, Eval: filepath.EvalSymlinks}, inner); !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want the root refused as not its work tree's top level", err)
	}
}
