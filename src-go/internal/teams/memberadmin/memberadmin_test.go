package memberadmin

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

type fakeSudo struct {
	readyErr error
	runErr   error
	stderr   string
	why      string
	argv     []string
}

func (f *fakeSudo) Ready(_ context.Context, why string) error {
	f.why = why
	return f.readyErr
}

func (f *fakeSudo) Capture(_ context.Context, argv ...string) (execx.Result, error) {
	f.argv = argv
	return execx.Result{Stdout: []byte("{}"), Stderr: []byte(f.stderr)}, f.runErr
}

const handle = "proj.1+local.podman"

// Park runs the teamchat-admin member verb as root through sudo, the team and the handle checked
// first and given as flags, never joined into a shell string.
func TestParkRunsTheMemberVerbThroughSudo(t *testing.T) {
	s := &fakeSudo{}
	if err := (Admin{Sudo: s}).Park(context.Background(), "alpha", handle); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/local/sbin/teamchat-admin", "member", "park", "--team", "alpha", "--handle", handle}
	if !slices.Equal(s.argv, want) || !strings.Contains(s.why, "teamchat-admin member park") {
		t.Fatalf("argv %v why %q", s.argv, s.why)
	}
}

func TestAnAdminVerbWithABadTeamOrHandleRunsNothing(t *testing.T) {
	s := &fakeSudo{}
	a := Admin{Sudo: s}
	if err := a.Park(context.Background(), "Not A Team", handle); err == nil {
		t.Fatal("a bad team was run")
	}
	if err := a.Park(context.Background(), "alpha", "--handle"); err == nil {
		t.Fatal("a bad handle was run")
	}
	if s.argv != nil || s.why != "" {
		t.Fatalf("ran %v after %q", s.argv, s.why)
	}
}

func TestAnAdminVerbWhoseSudoIsNotReadyRunsNothing(t *testing.T) {
	s := &fakeSudo{readyErr: errors.New("no terminal")}
	err := Admin{Sudo: s}.Park(context.Background(), "alpha", handle)
	if err == nil || !strings.Contains(err.Error(), "no terminal") || s.argv != nil {
		t.Fatalf("err %v argv %v", err, s.argv)
	}
}

func TestAnAdminVerbThatFailsCarriesItsStderr(t *testing.T) {
	s := &fakeSudo{runErr: errors.New("exit status 70"), stderr: "teamchat-admin: no such member\n"}
	err := Admin{Sudo: s}.Park(context.Background(), "alpha", handle)
	if err == nil || !strings.Contains(err.Error(), "no such member") || !strings.Contains(err.Error(), "exit status 70") {
		t.Fatalf("err %v", err)
	}
}

// Ready asks sudo for its credential and runs nothing; a refusal is the error.
func TestReadyAsksSudoAndRunsNothing(t *testing.T) {
	s := &fakeSudo{}
	if err := (Admin{Sudo: s}).Ready(context.Background()); err != nil || s.argv != nil || !strings.Contains(s.why, "teamchat-admin member park") {
		t.Fatalf("err %v argv %v why %q", err, s.argv, s.why)
	}
	s = &fakeSudo{readyErr: errors.New("no terminal")}
	if err := (Admin{Sudo: s}).Ready(context.Background()); err == nil || !strings.Contains(err.Error(), "no terminal") {
		t.Fatalf("err %v", err)
	}
}
