package login

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Plan 00282 Task 2.5 (Port 7): a v2 team opens in Element from the board, from the launcher
// `teamchat-admin element apply` writes, or for a team declared for Lightning from the v2 launcher.

const adminElement = "/usr/local/sbin/teamchat-admin element apply"

func (h rig) V2Launcher() string { return h.l.V2Launcher(teamtest.V2Team) }

func (h rig) launched() bool { return h.Fake.Called(teamtest.ClientLaunch) }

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
		if strings.HasPrefix(c.Line(), teamtest.ClientLaunch) {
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

// An apply that succeeded and wrote no launcher is said with apply's own words (the reason it
// gives, such as the team not being approved yet), never opened as if it had, and never with a
// command that waits on a stdin the person does not have.
func TestAnElementApplyThatWroteNoLauncherSaysItsOwnReason(t *testing.T) {
	h := newRig(t)
	h.OnErr(adminElement+" --consent", "element: ops is not approved yet\n", 0)
	h.Script.Fzf = []string{"|YES"}
	res, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team)
	out := h.ErrOut.String()
	if err != nil || res != flow.Refused || h.launched() || !strings.Contains(out, "wrote no launcher for ops") ||
		!strings.Contains(out, "ops is not approved yet") || strings.Contains(out, "element check") {
		t.Fatalf("%v %v stderr %q", res, err, out)
	}
}

// A launcher apply may have written but that cannot be looked at is refused with the failure, not
// as one apply wrote none.
func TestAnElementApplyWhoseLauncherCannotBeLookedAtSaysSo(t *testing.T) {
	h := newRig(t)
	h.Fake.OnFunc(strings.Fields(adminElement+" --consent"), func(execx.Cmd) (execx.Result, error) {
		if err := os.MkdirAll(filepath.Dir(h.V2Launcher()), 0o700); err != nil {
			return execx.Result{}, err
		}
		return execx.Result{}, os.Symlink(h.V2Launcher(), h.V2Launcher())
	})
	h.Script.Fzf = []string{"|YES"}
	res, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team)
	out := h.ErrOut.String()
	if err != nil || res != flow.Refused || h.launched() || strings.Contains(out, "wrote no launcher") ||
		!strings.Contains(out, "could not be looked at") || !strings.Contains(out, "too many levels of symbolic links") {
		t.Fatalf("%v %v stderr %q", res, err, out)
	}
}

func TestAnElementApplyThatWroteNoLauncherAndSaidNothingSaysSo(t *testing.T) {
	h := newRig(t)
	h.On(adminElement+" --consent", "", 0)
	h.Script.Fzf = []string{"|YES"}
	if _, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team); err != nil || !strings.Contains(h.ErrOut.String(), "printed nothing") {
		t.Fatalf("%v stderr %q", err, h.ErrOut.String())
	}
}

// The consent is one saved for the user across every team, saved before the profile is written:
// the question says so.
func TestTheConsentQuestionSaysItCoversEveryTeam(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|EXIT"}
	if _, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team); err != nil {
		t.Fatal(err)
	}
	header := strings.Join(strings.Fields(h.HeaderOf(0)), " ")
	if !strings.Contains(header, "covers every team") || !strings.Contains(header, "saved before") {
		t.Fatalf("header %q", header)
	}
}

const v2LightningHostVars = "teamchat_address: 192.0.2.10\nteamchat_teams:\n  - team: ops\n    state: present\n    port: 8460\n    description: \"An example team.\"\n    networks: []\n    humans: [alice]\n    trust:\n      kind: github\n      org: example-org\n" +
	"teamchat_element_teams:\n  - team: ops\n    client: lightning\n"

func (h rig) lightningLauncher() string { return lightning.LauncherV2(h.l.Home, teamtest.V2Team) }

// A v2 team declared for Lightning opens from the v2 Lightning launcher (teamchat-<team>-lightning),
// never the v1 name and never Element's.
func TestAV2TeamDeclaredForLightningOpensItsV2LightningLauncher(t *testing.T) {
	h := newRig(t)
	h.WriteHostVars(t, v2LightningHostVars)
	teamtest.MustWrite(t, h.lightningLauncher(), "[Desktop Entry]\n")
	teamtest.MustWrite(t, h.V2Launcher(), "[Desktop Entry]\n")
	h.On("systemd-run", "", 0)
	res, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team)
	if err != nil || res != flow.Done {
		t.Fatalf("%v %v: %s", res, err, h.ErrOut.String())
	}
	var line string
	for _, c := range h.Fake.Calls() {
		if strings.HasPrefix(c.Line(), teamtest.ClientLaunch) {
			line = c.Line()
		}
	}
	if !strings.HasSuffix(line, "setsid -w gio launch "+h.lightningLauncher()) || !strings.HasSuffix(h.lightningLauncher(), "teamchat-ops-lightning.desktop") {
		t.Fatalf("systemd-run %q", line)
	}
	if !strings.Contains(h.ErrOut.String(), "Opening ops in Lightning.") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

// Lightning's launcher for a v2 team comes only from the teamchat Lightning play: with none, the
// team is not opened, element apply is not run, and the refusal names the play.
func TestAV2TeamDeclaredForLightningWithNoLauncherNamesThePlay(t *testing.T) {
	h := newRig(t)
	h.WriteHostVars(t, v2LightningHostVars)
	res, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team)
	if err != nil || res != flow.Refused || h.launched() || h.Fake.Called(adminElement) ||
		!strings.Contains(h.ErrOut.String(), "play-teamchat-element.yml") {
		t.Fatalf("%v %v stderr %q", res, err, h.ErrOut.String())
	}
}

func TestAnUnreadableV2DeclarationRefusesTheOpen(t *testing.T) {
	h := newRig(t)
	h.WriteHostVars(t, "teamchat_element_teams: 3\n")
	if _, err := h.l.OpenV2Team(context.Background(), teamtest.V2Team); err == nil || h.launched() {
		t.Fatalf("an unreadable declaration opened a team: %v", err)
	}
}
