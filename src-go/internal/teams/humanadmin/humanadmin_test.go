package humanadmin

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
	stdout   string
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
	return execx.Result{Stdout: []byte(f.stdout), Stderr: []byte(f.stderr)}, f.runErr
}

const pw = "abcdefghijklmnopqrstuvwxyzABCDEF"

// Password runs `human password` as root through sudo with the team and name as flags, and answers
// the password the verb printed; the password is on no argv and in no error.
func TestPasswordRunsTheHumanVerbAndAnswersThePassword(t *testing.T) {
	s := &fakeSudo{stdout: `{"v":1,"team":"alpha","name":"alice","changed":["password"],"password":"` + pw + `"}`}
	got, err := (Admin{Sudo: s}).Password(context.Background(), "alpha", "alice")
	if err != nil || got != pw {
		t.Fatalf("got %q, %v", got, err)
	}
	want := []string{"/usr/local/sbin/teamchat-admin", "human", "password", "--team", "alpha", "--name", "alice"}
	if !slices.Equal(s.argv, want) || !strings.Contains(s.why, "teamchat-admin human password") {
		t.Fatalf("argv %v why %q", s.argv, s.why)
	}
	for _, a := range s.argv {
		if strings.Contains(a, pw) {
			t.Fatal("the password is in argv")
		}
	}
}

// A verb that failed after it set the password (the status refresh) still hands the password over
// with the error: it was set, and is shown nowhere else.
func TestAPasswordSetThenAFailureIsStillAnswered(t *testing.T) {
	s := &fakeSudo{
		stdout: `{"v":1,"team":"alpha","name":"alice","changed":["password"],"password":"` + pw + `"}`,
		runErr: errors.New("exit status 1"), stderr: "the status record: boom\n",
	}
	got, err := (Admin{Sudo: s}).Password(context.Background(), "alpha", "alice")
	if got != pw || err == nil || !strings.Contains(err.Error(), "the status record: boom") || strings.Contains(err.Error(), pw) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestAFailedPasswordSaysItsStderrAndNoPassword(t *testing.T) {
	s := &fakeSudo{runErr: errors.New("exit status 1"), stderr: "homeserver is down\n"}
	got, err := (Admin{Sudo: s}).Password(context.Background(), "alpha", "alice")
	if got != "" || err == nil || !strings.Contains(err.Error(), "homeserver is down") {
		t.Fatalf("got %q, %v", got, err)
	}
}

// An answer that holds no password is a failure, never an empty password shown as a success.
func TestAPasswordAnswerWithNoPasswordIsAnError(t *testing.T) {
	s := &fakeSudo{stdout: `{"v":1,"team":"alpha","name":"alice","changed":[]}`}
	if got, err := (Admin{Sudo: s}).Password(context.Background(), "alpha", "alice"); err == nil || got != "" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestDevicesAreTheSessionsTheVerbListed(t *testing.T) {
	s := &fakeSudo{stdout: `{"v":1,"team":"alpha","name":"alice","devices":[{"id":"D1","last_seen_ms":1800000000000},{"id":"D2","last_seen_ms":null}]}`}
	got, err := (Admin{Sudo: s}).Devices(context.Background(), "alpha", "alice")
	if err != nil || len(got) != 2 || got[0].ID != "D1" || got[0].LastSeenMS != 1800000000000 || got[1].ID != "D2" || got[1].LastSeenMS != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if want := []string{"/usr/local/sbin/teamchat-admin", "human", "devices", "--team", "alpha", "--name", "alice"}; !slices.Equal(s.argv, want) {
		t.Fatalf("argv %v", s.argv)
	}
}

func TestABadTeamOrNameRunsNothing(t *testing.T) {
	s := &fakeSudo{}
	a := Admin{Sudo: s}
	if _, err := a.Password(context.Background(), "Not A Team", "alice"); err == nil {
		t.Fatal("a bad team was run")
	}
	if _, err := a.Devices(context.Background(), "alpha", "--name"); err == nil {
		t.Fatal("a bad name was run")
	}
	if s.argv != nil || s.why != "" {
		t.Fatalf("ran %v after %q", s.argv, s.why)
	}
}

func TestASudoThatIsNotReadyRunsNothing(t *testing.T) {
	s := &fakeSudo{readyErr: errors.New("no password")}
	if _, err := (Admin{Sudo: s}).Password(context.Background(), "alpha", "alice"); err == nil || s.argv != nil {
		t.Fatalf("err %v ran %v", err, s.argv)
	}
}
