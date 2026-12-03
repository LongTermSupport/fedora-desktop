package login

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// Plan 00282 Task 2.5 (Port 7): a v2 team opens in Element from the board, from the launcher
// `teamchat-admin element apply` writes. Lightning has no v2 play yet (Task 1.2), so it is never
// offered for a v2 team.

const adminElement = "/usr/local/sbin/teamchat-admin element apply"

func (h rig) V2Launcher() string { return h.l.V2Launcher(teamtest.V2Team) }

func (h rig) launched() bool { return h.Fake.Called("systemd-run") }

func TestAV2TeamWithAnElementLauncherIsOpenedInIt(t *testing.T) {
	h := newRig(t)
	teamtest.MustWrite(t, h.V2Launcher(), "[Desktop Entry]\n")
	h.On("systemd-run", "", 0)
	res, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team)
	if err != nil || res != flow.Done {
		t.Fatalf("%v %v: %s", res, err, h.ErrOut.String())
	}
	var run execx.Cmd
	for _, c := range h.Fake.Calls() {
		if c.Name == "systemd-run" {
			run = c
		}
	}
	if !strings.HasSuffix(run.Line(), "setsid -w gio launch "+h.V2Launcher()) || !strings.HasSuffix(h.V2Launcher(), "-ops-element.desktop") {
		t.Fatalf("systemd-run %q", run.Line())
	}
	if h.Fake.Called(adminElement) {
		t.Fatal("a launcher that is there is not written again")
	}
	if !strings.Contains(h.ErrOut.String(), "Opening ops in Element.") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

// With no launcher the owner is asked the consent text first; yes writes the profile (as the
// user, not root: no sudo), with the team alone on stdin, and Element then opens.
func TestAV2TeamWithNoLauncherIsSetUpAfterTheConsentThenOpened(t *testing.T) {
	h := newRig(t)
	h.On("systemd-run", "", 0)
	var stdin string
	h.Fake.OnFunc(strings.Fields(adminElement+" --consent"), func(c execx.Cmd) (execx.Result, error) {
		data, err := io.ReadAll(c.Stdin)
		stdin = string(data)
		teamtest.MustWrite(t, h.V2Launcher(), "[Desktop Entry]\n")
		return execx.Result{}, err
	})
	h.Script.Fzf = []string{"|YES"}
	if _, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team); err != nil {
		t.Fatalf("%v: %s", err, h.ErrOut.String())
	}
	if stdin != `[{"team":"ops"}]` {
		t.Fatalf("stdin %q", stdin)
	}
	header := strings.Join(strings.Fields(h.HeaderOf(0)), " ")
	if !strings.Contains(header, "keeps your session token in your home directory") {
		t.Fatalf("the consent text was not asked: %q", header)
	}
	for _, c := range h.Fake.Calls() {
		if c.Name == "sudo" {
			t.Fatalf("element apply runs as the user, not through sudo: %q", c.Line())
		}
	}
	if !h.launched() {
		t.Fatal("Element was not opened")
	}
}

func TestADeclinedConsentWritesNothingAndOpensNothing(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|EXIT"}
	if _, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team); err != nil {
		t.Fatal(err)
	}
	if h.Fake.Called(adminElement) || h.launched() || !strings.Contains(h.ErrOut.String(), "Element was not set up for ops") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

func TestAFailedElementApplySaysItsReasonAndOpensNothing(t *testing.T) {
	h := newRig(t)
	h.OnErr(adminElement+" --consent", "element: refused: ops has no approved url\n", 64)
	h.Script.Fzf = []string{"|YES"}
	res, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team)
	if err != nil || res != flow.Refused || h.launched() || !strings.Contains(h.ErrOut.String(), "ops has no approved url") {
		t.Fatalf("%v %v stderr %q", res, err, h.ErrOut.String())
	}
}

// An apply that succeeded and wrote no launcher is said, never opened as if it had.
func TestAnElementApplyThatWroteNoLauncherIsSaid(t *testing.T) {
	h := newRig(t)
	h.On(adminElement+" --consent", "", 0)
	h.Script.Fzf = []string{"|YES"}
	res, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team)
	if err != nil || res != flow.Refused || h.launched() || !strings.Contains(h.ErrOut.String(), "wrote no launcher for ops") {
		t.Fatalf("%v %v stderr %q", res, err, h.ErrOut.String())
	}
}
