package toolrange_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

func command(t *testing.T, ranges string, inContainer bool) (env toolrange.Env, out, errs *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	if ranges != "" {
		if err := os.Mkdir(filepath.Join(root, "vars"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, toolrange.RangeFile), []byte(ranges), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	copyPins(t, root)
	out, errs = &bytes.Buffer{}, &bytes.Buffer{}
	return toolrange.Env{
		Getenv: func(k string) string {
			return map[string]string{toolrange.RootEnv: root}[k]
		},
		InContainer: func() bool { return inContainer }, LockPath: filepath.Join(root, "lock.json"),
		Files: t.TempDir(),
		Out:   out, Err: errs,
	}, out, errs
}

func TestTheCommandReadsTheRangesOfItsCheckout(t *testing.T) {
	env, out, errs := command(t, pairText, false)
	if code := env.Run(context.Background(), []string{"status"}); code != term.ExitOK || !strings.Contains(out.String(), "ccy: not on this host") {
		t.Fatalf("exit %d, out %q, err %q", code, out, errs)
	}
}

func TestTheCommandRefusesWhereItCannotWork(t *testing.T) {
	for name, tc := range map[string]struct {
		ranges      string
		inContainer bool
		says        string
	}{
		"no range file":  {"", false, "tool ranges are not in use"},
		"a bad one":      {"tools: []", false, "names no tool"},
		"in a container": {pairText, true, "run it on the host"},
	} {
		env, out, errs := command(t, tc.ranges, tc.inContainer)
		if code := env.Run(context.Background(), []string{"status"}); code != term.ExitFailure || out.Len() != 0 || !strings.Contains(errs.String(), tc.says) {
			t.Errorf("%s: exit %d, out %q, err %q", name, code, out, errs)
		}
	}
}

func TestTheCommandHelpsAnywhere(t *testing.T) {
	env, out, errs := command(t, "", true)
	if code := env.Run(context.Background(), []string{"--help"}); code != term.ExitOK || !strings.Contains(out.String(), "usage: tool-versions") || errs.Len() != 0 {
		t.Fatalf("exit %d, out %q, err %q", code, out, errs)
	}
}

func TestTheCommandOutsideItsWrapperIsRefused(t *testing.T) {
	env, out, errs := command(t, pairText, false)
	env.Getenv = func(string) string { return "" }
	if code := env.Run(context.Background(), []string{"status"}); code != term.ExitFailure || out.Len() != 0 || !strings.Contains(errs.String(), "scripts/tool-versions.bash") {
		t.Fatalf("exit %d, out %q, err %q", code, out, errs)
	}
}

// Ending a hold that is not there takes the play lock and lets it go, and needs no root.
func TestAChangingVerbTakesTheRealPlayLock(t *testing.T) {
	env, out, errs := command(t, "tool_ranges_enabled: true\n"+pairText, false)
	helpers, err := filepath.Abs("../../../helpers")
	if err != nil {
		t.Fatal(err)
	}
	runtimeDir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("FEDORA_DESKTOP_PLAY_LOCK_WAIT", "0") // a lock the first run kept fails the second
	if err := os.Symlink(helpers, filepath.Join(env.Getenv(toolrange.RootEnv), "helpers")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		errs.Reset()
		if code := env.Run(context.Background(), []string{"release", "ccy", "0.1.5"}); code != term.ExitUsage || !strings.Contains(errs.String(), "not held back") {
			t.Fatalf("exit %d, out %q, err %q", code, out, errs)
		}
	}
	if note, err := os.ReadFile(filepath.Join(runtimeDir, "fedora-desktop-plays.lock")); err != nil || !strings.Contains(string(note), "what=tool-versions") {
		t.Errorf("%q %v", note, err)
	}
}
