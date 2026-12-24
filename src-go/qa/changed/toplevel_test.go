package changed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// Issue #752: a directory inside another checkout is refused, not diffed as that checkout.
func TestOpenTreeRefusesARootInsideAnotherCheckout(t *testing.T) {
	outer := t.TempDir()
	if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: outer}); err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	inner := filepath.Join(outer, "copy")
	scripts := filepath.Join(inner, "scripts")
	if err := os.MkdirAll(scripts, 0o750); err != nil {
		t.Fatal(err)
	}
	s := &session{env: Env{Getenv: noEnv, Umask: keepUmask, Runner: proc.OS{}}, root: inner, scripts: scripts}
	defer s.cleanup()
	var notTop *gittree.NotTopLevelError
	if err := s.openTree(context.Background()); !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want the root refused as not its work tree's top level", err)
	}
}
