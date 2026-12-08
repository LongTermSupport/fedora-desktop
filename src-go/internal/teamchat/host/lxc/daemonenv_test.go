package lxc

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/guestfacts"
)

const (
	envRuntime  = "/run/teamchat-session-k1"
	envCheckout = "/srv/agent1/src/repo"
	envFile     = envCheckout + "/" + DaemonEnvFile
)

func TestDaemonEnvAcceptsPathsOfThisSession(t *testing.T) {
	for _, text := range []string{
		"",
		"# a comment\n\nHOOKS_DAEMON_HOSTNAME=role\n",
		"export CLAUDE_HOOKS_SOCKET_PATH=" + envRuntime + "/d.sock\n",
		"CLAUDE_HOOKS_PID_PATH=\"" + envCheckout + "/.claude/hooks-daemon/untracked/d.pid\"\n",
		"XDG_RUNTIME_DIR='" + envRuntime + "'\n",
	} {
		if err := CheckDaemonEnv([]byte(text), envFile, envRuntime, envCheckout); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// Issue #531's seat: an env file an install under another uid left behind sends every hook's
// `start` to another socket, and single-daemon enforcement stops the session's daemon.
func TestDaemonEnvRefusesAPathOutsideThisSessionNamingFileAndLine(t *testing.T) {
	for _, tc := range []struct{ text, name string }{
		{"# old install\nexport CLAUDE_HOOKS_SOCKET_PATH=/run/user/1000/hooks-daemon-1a2b.sock\n", "CLAUDE_HOOKS_SOCKET_PATH"},
		{"CLAUDE_HOOKS_PID_PATH=/tmp/hooks-daemon-1001/d.pid\n", "CLAUDE_HOOKS_PID_PATH"},
		{"CLAUDE_HOOKS_LOG_PATH=$XDG_RUNTIME_DIR/d.log\n", "CLAUDE_HOOKS_LOG_PATH"},
		{"XDG_RUNTIME_DIR=/run/user/1001\n", "XDG_RUNTIME_DIR"},
		{"CLAUDE_HOOKS_SOCKET_PATH=" + envRuntime + "-other/d.sock\n", "CLAUDE_HOOKS_SOCKET_PATH"},
		{"CLAUDE_HOOKS_SOCKET_PATH=" + envRuntime + "/../x/d.sock\n", "CLAUDE_HOOKS_SOCKET_PATH"},
	} {
		err := CheckDaemonEnv([]byte(tc.text), envFile, envRuntime, envCheckout)
		if !errors.Is(err, guestfacts.ErrRefused) {
			t.Errorf("%q: got %v, want refused", tc.text, err)
			continue
		}
		line := "line 1"
		if strings.HasPrefix(tc.text, "#") {
			line = "line 2"
		}
		for _, want := range []string{envFile, line, tc.name, envRuntime, "the project's repository"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q: the refusal does not name %q: %v", tc.text, want, err)
			}
		}
	}
}

func TestRestartRefusesAStaleDaemonEnvFileBeforeSystemd(t *testing.T) {
	w := placed(t)
	file := filepath.Join(w.lxc.boxes["c1"].dir, checkout, DaemonEnvFile)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("CLAUDE_HOOKS_SOCKET_PATH=/run/user/1000/d.sock\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := w.restart()
	herr, ok := errors.AsType[*host.Error](err)
	if !ok || !herr.Drift || herr.Step != stepDaemonEnv || !strings.Contains(err.Error(), DaemonEnvFile) {
		t.Fatalf("err %v", err)
	}
	if len(w.bus.calls) != 0 {
		t.Fatalf("systemd called: %v", w.bus.calls)
	}
}

func TestRestartPassesASeatWithNoDaemonEnvFile(t *testing.T) {
	w := placed(t)
	if err := w.restart(); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(w.bus.calls, "Restart "+unitOf(t, "t1")) {
		t.Fatalf("systemd %v", w.bus.calls)
	}
}
