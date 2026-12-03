package systemd

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestUnitActiveReadsTheExitStatus(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "is-active", "--quiet", "vsftpd"}, execx.Result{})
	s := &Systemd{Runner: f}
	up, err := s.UnitActive(context.Background(), "vsftpd")
	if err != nil || !up {
		t.Fatalf("active unit: %v %v", up, err)
	}
	f.On([]string{"systemctl", "is-active", "--quiet", "vsftpd"}, execx.Result{ExitCode: 3})
	up, err = s.UnitActive(context.Background(), "vsftpd")
	if err != nil || up {
		t.Fatalf("inactive unit: %v %v", up, err)
	}
}

func TestUnitActiveSystemctlThatCannotRunIsAnError(t *testing.T) {
	f := &execx.Fake{}
	f.OnError([]string{"systemctl"}, &execx.NotInstalledError{Name: "systemctl"})
	if _, err := (&Systemd{Runner: f}).UnitActive(context.Background(), "vsftpd"); !execx.IsNotInstalled(err) {
		t.Fatalf("got %v", err)
	}
}

// is-enabled prints its word whatever its exit (disabled and not-found exit 1); only a run with
// no word, or a systemctl that could not run, is an error.
func TestUnitEnabledIsSystemctlsWord(t *testing.T) {
	f := &execx.Fake{}
	s := &Systemd{Runner: f}
	for _, tc := range []struct {
		res  execx.Result
		want string
	}{
		{execx.Result{Stdout: []byte("enabled\n")}, "enabled"},
		{execx.Result{Stdout: []byte("disabled\n"), ExitCode: 1}, "disabled"},
		{execx.Result{Stdout: []byte("not-found\n"), ExitCode: 1}, "not-found"},
	} {
		f.On([]string{"systemctl", "is-enabled", "boot.service"}, tc.res)
		if got, err := s.UnitEnabled(context.Background(), "boot.service"); err != nil || got != tc.want {
			t.Fatalf("%q: %q %v", tc.res.Stdout, got, err)
		}
	}
	f.On([]string{"systemctl", "is-enabled", "boot.service"}, execx.Result{Stderr: []byte("Failed to connect to bus"), ExitCode: 1})
	if _, err := s.UnitEnabled(context.Background(), "boot.service"); err == nil || !strings.Contains(err.Error(), "systemctl is-enabled boot.service") {
		t.Fatalf("no word: %v", err)
	}
	f.OnError([]string{"systemctl"}, &execx.NotInstalledError{Name: "systemctl"})
	if _, err := s.UnitEnabled(context.Background(), "boot.service"); !execx.IsNotInstalled(err) {
		t.Fatalf("not installed: %v", err)
	}
}

func TestDefaultTargetIsSystemctlsAnswer(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "get-default"}, execx.Result{Stdout: []byte("multi-user.target\n")})
	target, err := (&Systemd{Runner: f}).DefaultTarget(context.Background())
	if err != nil || target != "multi-user.target" {
		t.Fatalf("got %q %v", target, err)
	}
}

func TestUserUnitEnvironmentIsSystemctlsValue(t *testing.T) {
	f := &execx.Fake{}
	argv := []string{"systemctl", "--user", "show", "--property=Environment", "--value", "a.service"}
	f.On(argv, execx.Result{Stdout: []byte("A=1 B=2\n")})
	env, err := (&Systemd{Runner: f}).UserUnitEnvironment(context.Background(), "a.service")
	if err != nil || env != "A=1 B=2" {
		t.Fatalf("got %q %v", env, err)
	}
	f.On(argv, execx.Result{ExitCode: 1})
	if _, err = (&Systemd{Runner: f}).UserUnitEnvironment(context.Background(), "a.service"); err == nil ||
		!strings.Contains(err.Error(), "systemctl --user show a.service") {
		t.Fatalf("got %v", err)
	}
}

func TestSetUserScopeMemoryIsOneRuntimeSetProperty(t *testing.T) {
	f := &execx.Fake{}
	argv := []string{
		"systemctl", "--user", "set-property", "--runtime", "app-x-1.scope",
		"MemoryHigh=3221225472", "MemoryMax=4294967296",
	}
	f.On(argv, execx.Result{})
	s := &Systemd{Runner: f}
	if err := s.SetUserScopeMemory(context.Background(), "app-x-1.scope", 3<<30, 4<<30); err != nil {
		t.Fatal(err)
	}
	if calls := f.Calls(); len(calls) != 1 {
		t.Fatalf("ran %v", calls)
	}
	f.On(argv, execx.Result{ExitCode: 1})
	if err := s.SetUserScopeMemory(context.Background(), "app-x-1.scope", 3<<30, 4<<30); err == nil ||
		!strings.Contains(err.Error(), "systemctl --user set-property app-x-1.scope") {
		t.Fatalf("got %v", err)
	}
}

func TestDefaultTargetFailureNamesTheVerb(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "get-default"}, execx.Result{ExitCode: 1})
	if _, err := (&Systemd{Runner: f}).DefaultTarget(context.Background()); err == nil || !strings.Contains(err.Error(), "systemctl get-default") {
		t.Fatalf("got %v", err)
	}
}

func rootFor(f *execx.Fake) *sudo.Sudo {
	return &sudo.Sudo{
		Runner: f,
		Term:   &term.Term{Err: &bytes.Buffer{}, IsTerminal: func(any) bool { return false }, Getenv: func(string) string { return "" }},
		Stdin:  strings.NewReader(""),
		Stdout: &bytes.Buffer{},
	}
}

func TestRootVerbsRunSystemctlThroughSudo(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "systemctl"}, execx.Result{})
	s := &Systemd{Runner: f}
	root := rootFor(f)
	ctx := context.Background()
	if err := s.StartAsRoot(ctx, root, "vsftpd"); err != nil {
		t.Fatal(err)
	}
	if err := s.StopAsRoot(ctx, root, "vsftpd"); err != nil {
		t.Fatal(err)
	}
	if err := s.DaemonReloadAsRoot(ctx, root); err != nil {
		t.Fatal(err)
	}
	want := []string{"sudo -n systemctl start vsftpd", "sudo -n systemctl stop vsftpd", "sudo -n systemctl daemon-reload"}
	calls := f.Calls()
	for i, w := range want {
		if calls[i].Line() != w {
			t.Errorf("call %d: %q, want %q", i, calls[i].Line(), w)
		}
	}
}

func TestRootVerbFailureNamesTheVerb(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "systemctl"}, execx.Result{ExitCode: 5})
	err := (&Systemd{Runner: f}).StartAsRoot(context.Background(), rootFor(f), "vsftpd")
	var exitErr *execx.ExitError
	if !errors.As(err, &exitErr) || !strings.Contains(err.Error(), "systemctl start vsftpd") {
		t.Fatalf("got %v", err)
	}
}
