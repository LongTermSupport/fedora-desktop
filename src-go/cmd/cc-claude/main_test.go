package main

import (
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccclaude"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The run is in a checkout of its own outside this repository, under a state directory of its
// own: the test's working directory is this repository, whose CLAUDE.md files no approval
// covers, so the claude-config check (Plan 00266 Task A.7) would refuse it there.
func TestRunDispatchesThroughTheApp(t *testing.T) {
	fake := &execx.Fake{}
	app := ccclaude.NewApp()
	app.Execer = fake
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	app.Getwd = func() (string, error) { return checkout, nil }
	app.Getenv = func(k string) string {
		if k == "CCY_STATE_DIR" {
			return state
		}
		return ""
	}
	if code := run(app, []string{"--resume", "x"}); code != term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	if execs := fake.Execs(); len(execs) != 1 || execs[0].Line() != "claude --resume x" {
		t.Fatalf("execs %v", execs)
	}
}
