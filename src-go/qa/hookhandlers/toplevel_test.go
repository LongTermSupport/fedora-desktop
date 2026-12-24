package hookhandlers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// Issue #752: a directory inside another checkout is refused, never sent to that checkout's daemon.
func TestTheDaemonOfARootInsideAnotherCheckoutIsRefused(t *testing.T) {
	outer := t.TempDir()
	if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: outer}); err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	inner := filepath.Join(outer, "copy")
	if err := os.Mkdir(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	g := &gate{env: Env{
		Runner:  proc.OS{},
		Resolve: filepath.EvalSymlinks,
		Getenv:  func(string) string { return "" },
		IsDir:   func(p string) (bool, error) { return p == inner, nil },
	}, root: inner}
	var notTop *gittree.NotTopLevelError
	if _, err := g.daemonDir(); !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want the root refused as not its work tree's top level", err)
	}
}
