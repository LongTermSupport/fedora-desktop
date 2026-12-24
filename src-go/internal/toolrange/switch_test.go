package toolrange_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// A checkout whose ranges are off, or do not say, changes no host: the plays there still install
// the pins. It is refused before the play lock, so a run that holds it is not waited for.
func TestWhileTheSwitchIsOffNoVerbChangesTheHost(t *testing.T) {
	for name, head := range map[string]string{"off": "tool_ranges_enabled: false\n", "not said": ""} {
		for _, args := range [][]string{{"update"}, {"update", "ccy"}, {"rollback", "ccy"}, {"hold", "ccy", "0.1.5"}, {"release", "ccy", "0.1.5"}} {
			env, out, errs := command(t, head+pairText, false)
			runtimeDir := t.TempDir()
			t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
			code := env.Run(context.Background(), args)
			if code != term.ExitFailure || out.Len() != 0 || !strings.Contains(errs.String(), "not switched on") {
				t.Errorf("%s, %q: exit %d, out %q, err %q", name, args, code, out, errs)
			}
			if left, err := os.ReadDir(runtimeDir); err != nil || len(left) != 0 {
				t.Errorf("%s, %q: the play lock was asked for: %v %v", name, args, left, err)
			}
			if _, err := os.Stat(env.LockPath); err == nil {
				t.Errorf("%s, %q: a tool lock was written", name, args)
			}
		}
		env, out, errs := command(t, head+pairText, false)
		if code := env.Run(context.Background(), []string{"status"}); code != term.ExitOK || !strings.Contains(out.String(), "not on this host") {
			t.Errorf("%s, status: exit %d, out %q, err %q", name, code, out, errs)
		}
	}
}

func TestASwitchThatIsNoYesOrNoIsRefused(t *testing.T) {
	env, out, errs := command(t, "tool_ranges_enabled: soon\n"+pairText, false)
	if code := env.Run(context.Background(), []string{"status"}); code != term.ExitFailure || out.Len() != 0 || !strings.Contains(errs.String(), "vars/tool-ranges.yml") {
		t.Fatalf("exit %d, out %q, err %q", code, out, errs)
	}
}
