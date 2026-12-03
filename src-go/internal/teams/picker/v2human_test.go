package picker

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/humanadmin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// Plan 00282 Task 2.5 (Port 6): a v2 team's person has a menu: a new password (made and shown once
// by `teamchat-admin human password`) and the sessions signed in (`human devices`).

const v2NewPassword = "abcdefghijklmnopqrstuvwxyzABCDEF"

// fakeHumans stands in for teamchat-admin's human verbs.
type fakeHumans struct {
	password string
	err      error
	devices  []humanadmin.Device
	calls    []string
}

func (f *fakeHumans) Password(_ context.Context, team, name string) (string, error) {
	f.calls = append(f.calls, "password "+team+" "+name)
	return f.password, f.err
}

func (f *fakeHumans) Devices(_ context.Context, team, name string) ([]humanadmin.Device, error) {
	f.calls = append(f.calls, "devices "+team+" "+name)
	return f.devices, f.err
}

func v2HumanRow(state, sessions string) board.Row {
	return board.Row{
		Team: teamtest.V2Team, Member: "alice", Kind: board.KindHuman, State: state, Session: sessions,
		Handle: "-", Dir: "-", V2: true,
	}
}

func (h rig) withHumans(f *fakeHumans) { h.p.Humans = f }

func TestAV2HumansMenuHasANewPasswordTheirSessionsAndHelp(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	want := []string{"New password — signs out alice's 2 sessions on the homeserver", "List alice's signed-in sessions", helpLabel}
	if got := h.labels(r, v2HumanRow("enrolled", "2 sessions")); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	want[0] = "Sign in: set a password (shown once)"
	if got := h.labels(r, v2HumanRow("enrolled", "none")); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	if got := h.labels(r, v2HumanRow("removed", "1 session")); !slices.Equal(got, []string{helpLabel}) {
		t.Fatalf("a removed person's menu %q", got)
	}
}

func TestANewPasswordForAV2HumanIsShownOnceOnTheSecretScreen(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	f := &fakeHumans{password: v2NewPassword}
	h.withHumans(f)
	h.Script.Fzf = []string{"|YES"}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actPassword, v2HumanRow("enrolled", "none")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.calls, []string{"password " + teamtest.V2Team + " alice"}) {
		t.Fatalf("calls %q", f.calls)
	}
	shown := h.ErrOut.String()
	if !strings.Contains(shown, "Username    alice") || !strings.Contains(shown, "Password    "+v2NewPassword) {
		t.Fatalf("stderr %q", shown)
	}
	if h.Out.String() != "" {
		t.Fatalf("stdout %q: the password is not the payload", h.Out.String())
	}
}

func TestADeclinedNewPasswordForAV2HumanSetsNothing(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	f := &fakeHumans{password: v2NewPassword}
	h.withHumans(f)
	h.Script.Fzf = []string{"|EXIT"}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actPassword, v2HumanRow("enrolled", "2 sessions")); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 || strings.Contains(h.ErrOut.String(), v2NewPassword) {
		t.Fatalf("calls %q stderr %q", f.calls, h.ErrOut.String())
	}
	h.wantErr(t, "No password was set for alice.")
}

// A verb that set the password and then failed shows the password, then says the failure; one that
// set nothing shows no password.
func TestAPasswordFailureIsSaidAndAPasswordAlreadySetIsStillShown(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	h.withHumans(&fakeHumans{password: v2NewPassword, err: errors.New("the status record: boom")})
	h.Script.Fzf = []string{"|YES"}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actPassword, v2HumanRow("enrolled", "none")); err != nil {
		t.Fatal(err)
	}
	h.wantErr(t, "Password    "+v2NewPassword, "the status record: boom")

	h = newRig(t)
	h.withV2(t)
	h.withHumans(&fakeHumans{err: errors.New("homeserver is down")})
	h.Script.Fzf = []string{"|YES"}
	r = h.run1(t)
	if _, err := r.do(context.Background(), actPassword, v2HumanRow("enrolled", "none")); err != nil {
		t.Fatal(err)
	}
	h.wantErr(t, "homeserver is down", "No password was set for alice")
}

func TestAV2HumansSessionsAreListed(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	f := &fakeHumans{devices: []humanadmin.Device{{ID: "D1", LastSeenMS: 1_800_000_000_000}, {ID: "D2"}}}
	h.withHumans(f)
	r := h.run1(t)
	if _, err := r.do(context.Background(), actDevices, v2HumanRow("enrolled", "2 sessions")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.calls, []string{"devices " + teamtest.V2Team + " alice"}) {
		t.Fatalf("calls %q", f.calls)
	}
	h.wantErr(t, "alice has 2 sessions on "+teamtest.V2Team, "D1, last seen 2027-01-15T08:00:00Z", "D2, never seen")
}

// With no human verbs wired the lines are refused by name, and nothing runs.
func TestAV2HumanLineWithNoAdminWiredIsRefusedByName(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	for _, id := range []string{actPassword, actDevices} {
		if _, err := r.do(context.Background(), id, v2HumanRow("enrolled", "none")); err != nil {
			t.Fatal(err)
		}
	}
	h.wantErr(t, "teamchat-admin's human verbs are not wired in this build")
}
