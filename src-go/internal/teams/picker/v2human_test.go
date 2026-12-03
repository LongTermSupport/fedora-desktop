package picker

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/humanadmin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Plan 00282 Task 2.5 (Port 6): a v2 team's person has a menu: a new password (made and shown once
// by `teamchat-admin human password`) and the sessions signed in (`human devices`).

const v2NewPassword = "abcdefghijklmnopqrstuvwxyzABCDEF"

// fakeHumans stands in for teamchat-admin's human verbs.
type fakeHumans struct {
	password string
	err      error
	devices  []humanadmin.Device
	// devicesErr fails the sessions list alone.
	devicesErr error
	calls      []string
}

func (f *fakeHumans) Password(_ context.Context, team, name string) (string, error) {
	f.calls = append(f.calls, "password "+team+" "+name)
	return f.password, f.err
}

func (f *fakeHumans) Devices(_ context.Context, team, name string) ([]humanadmin.Device, error) {
	f.calls = append(f.calls, "devices "+team+" "+name)
	if f.devicesErr != nil {
		return nil, f.devicesErr
	}
	return f.devices, nil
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
	want := []string{"New password — signs out alice's 2 sessions on the homeserver", "List alice's signed-in sessions", "Open " + teamtest.V2Team + " in Element", helpLabel}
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
	if !slices.Equal(f.calls, []string{"devices " + teamtest.V2Team + " alice", "password " + teamtest.V2Team + " alice"}) {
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
	if slices.Contains(f.calls, "password "+teamtest.V2Team+" alice") || strings.Contains(h.ErrOut.String(), v2NewPassword) {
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

// Open in Element on a v2 team's row or its person's runs the v2 flow (the launcher
// `teamchat-admin element apply` writes), never the v1 one, and Lightning is not offered.
func TestOpeningAV2TeamInElementUsesTheV2Launcher(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	teamtest.MustWrite(t, h.p.Login.V2Launcher(teamtest.V2Team), "[Desktop Entry]\n")
	h.On("systemd-run", "", 0)
	r := h.run1(t)
	if _, err := r.do(context.Background(), actElement, v2HumanRow("enrolled", "none")); err != nil {
		t.Fatalf("%v: %s", err, h.ErrOut.String())
	}
	h.wantErr(t, "Opening "+teamtest.V2Team+" in Element.")
}

// The question is asked from the sessions the homeserver lists now, never from the record's
// count: a person who signed in since the last health check is warned and the default is No.
func TestTheNewPasswordQuestionReadsTheSessionsLive(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	f := &fakeHumans{password: v2NewPassword, devices: []humanadmin.Device{{ID: "D1"}, {ID: "D2"}}}
	h.withHumans(f)
	h.Script.Fzf = []string{"|EXIT"}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actPassword, v2HumanRow("enrolled", "none")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.calls, []string{"devices " + teamtest.V2Team + " alice"}) {
		t.Fatalf("calls %q: the sessions are read before the question and no password is made", f.calls)
	}
	header := strings.Join(strings.Fields(h.HeaderOf(0)), " ")
	if !strings.Contains(header, "This signs out alice's 2 sessions on the homeserver.") || !slices.Contains(h.Script.FzfArgs[0], "--bind=start:last") {
		t.Fatalf("header %q args %q", header, h.Script.FzfArgs[0])
	}
}

func TestANewPasswordWhoseSessionsCannotBeReadIsRefusedByName(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	f := &fakeHumans{password: v2NewPassword, devicesErr: errors.New("homeserver is down")}
	h.withHumans(f)
	r := h.run1(t)
	res, err := r.do(context.Background(), actPassword, v2HumanRow("enrolled", "none"))
	if err != nil || res != flow.Refused || slices.Contains(f.calls, "password "+teamtest.V2Team+" alice") {
		t.Fatalf("%v %v calls %q", res, err, f.calls)
	}
	h.wantErr(t, "homeserver is down", "No password was set for alice")
}

// The failure after a password was set is said again once the secret screen is closed, and the
// flow is not a success.
func TestAFailureAfterThePasswordWasSetIsSaidOnTheNormalScreenToo(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	h.withHumans(&fakeHumans{password: v2NewPassword, err: errors.New("the status record: boom")})
	h.Script.Fzf = []string{"|YES"}
	r := h.run1(t)
	res, err := r.do(context.Background(), actPassword, v2HumanRow("enrolled", "none"))
	if err != nil || res != flow.Refused {
		t.Fatalf("%v %v", res, err)
	}
	out := h.ErrOut.String()
	cut := strings.LastIndex(out, term.AltScreenOff)
	if cut < 0 {
		t.Fatalf("no secret screen: %q", out)
	}
	if secret, after := out[:cut], out[cut:]; !strings.Contains(secret, v2NewPassword) || strings.Contains(after, v2NewPassword) ||
		!strings.Contains(after, "the status record: boom") {
		t.Fatalf("secret screen %q, then %q", secret, after)
	}
}
