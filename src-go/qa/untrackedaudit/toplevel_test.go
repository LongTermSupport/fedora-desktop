package untrackedaudit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// Issue #752: a directory inside another checkout is refused, never audited as that checkout.
func TestAskRefusesARootInsideAnotherCheckout(t *testing.T) {
	outer := t.TempDir()
	if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: outer}); err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	inner := filepath.Join(outer, "copy")
	if err := os.Mkdir(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	g := gitAsker{run: proc.OS{}, eval: filepath.EvalSymlinks, root: inner, trees: map[string]gittree.Tree{}}
	var notTop *gittree.NotTopLevelError
	if _, err := g.ask(context.Background(), "", "worktree", "list", "--porcelain"); !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want the root refused as not its work tree's top level", err)
	}
}
