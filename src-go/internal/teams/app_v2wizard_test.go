package teams

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// declines answers every question with a no, a cancel of every line and a leave of every pick.
type declines struct{}

func (declines) Input(context.Context, ui.Heading, string, string, string) (string, error) {
	return "", ui.ErrCancelled
}

func (declines) Confirm(context.Context, ui.Heading, string, bool) (bool, error) { return false, nil }

func (declines) Pick(context.Context, ui.Heading, string, []string) (int, error) {
	return 0, ui.ErrLeave
}

const presentGamma = "teamchat_address: 192.0.2.10\nteamchat_teams:\n  - team: gamma\n    state: present\n    port: 8460\n" +
	"    description: \"An example team.\"\n    networks: []\n    humans: [alice]\n    trust:\n      kind: github\n      org: example-org\n"

func v2Harness(t *testing.T) harness {
	t.Helper()
	h := newHarness(t)
	h.WriteHostVars(t, presentGamma)
	h.app.V2Wizard.Prompts = declines{}
	return h
}

func TestRemoveOfADeclaredV2TeamIsTheV2TakeDownNotTheV1Remove(t *testing.T) {
	h := v2Harness(t)
	if code := h.app.Run([]string{"remove", "gamma"}); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, h.ErrOut.String())
	}
	if !strings.Contains(h.ErrOut.String(), "Nothing was written") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

func TestSettingsAndRenameAreV2Wizards(t *testing.T) {
	h := v2Harness(t)
	if code := h.app.Run([]string{"settings", "gamma"}); code != term.ExitOK {
		t.Fatalf("settings: exit %d, stderr %q", code, h.ErrOut.String())
	}
	if code := h.app.Run([]string{"settings", "nobody"}); code != term.ExitFailure || !strings.Contains(h.ErrOut.String(), "not declared") {
		t.Fatalf("settings of an undeclared team: exit %d, stderr %q", code, h.ErrOut.String())
	}
	if code := h.app.Run([]string{"rename", "gamma", "Gamma Team"}); code != term.ExitOK {
		t.Fatalf("rename: exit %d, stderr %q", code, h.ErrOut.String())
	}
	b, err := os.ReadFile(h.Host.HostVars)
	if err != nil || !strings.Contains(string(b), "Gamma Team") {
		t.Fatalf("the host_vars after rename: %q, %v", b, err)
	}
	if !strings.Contains(h.ErrOut.String(), "./CLAUDE/Plan/meta-deploy.bash") {
		t.Errorf("rename did not name the host-run route: %q", h.ErrOut.String())
	}
}

func TestV2WizardUsageErrors(t *testing.T) {
	h := v2Harness(t)
	for _, args := range [][]string{{"settings"}, {"settings", "a", "b"}, {"rename"}, {"rename", "a", "b", "c"}, {"create", "--teamchat", "x"}} {
		if code := h.app.Run(args); code != term.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

func TestCreateTeamchatIsTheV2Wizard(t *testing.T) {
	h := v2Harness(t)
	if code := h.app.Run([]string{"create", "--teamchat"}); code != term.ExitCancelled {
		t.Fatalf("exit %d, stderr %q", code, h.ErrOut.String())
	}
}

func TestLxcAddOfADeclaredV2TeamIsTheV2Wizard(t *testing.T) {
	h := v2Harness(t)
	h.app.V2Wizard.Lister, h.app.V2Wizard.Ready = noContainers{}, nil
	if code := h.app.Run([]string{"lxc-add", "gamma"}); code != term.ExitFailure || !strings.Contains(h.ErrOut.String(), "no LXC container is running") {
		t.Fatalf("exit %d, stderr %q", code, h.ErrOut.String())
	}
}

type noContainers struct{}

func (noContainers) Containers(context.Context) ([]string, []string, error) { return nil, nil, nil }

func (noContainers) Users(context.Context, string) ([]string, error) { return nil, nil }

func TestABrokenHostVarsRefusesAV2CapableTeamByNameInsteadOfTheV1Flow(t *testing.T) {
	for _, sub := range []string{"remove", "lxc-add"} {
		h := v2Harness(t)
		h.WriteHostVars(t, "teamchat_teams: 3\n")
		if code := h.app.Run([]string{sub, "gamma"}); code != term.ExitFailure {
			t.Fatalf("%s: exit %d, stderr %q", sub, code, h.ErrOut.String())
		}
		if !strings.Contains(h.ErrOut.String(), "gamma") || !strings.Contains(h.ErrOut.String(), "host_vars") {
			t.Errorf("%s: the refusal does not name the team and the host_vars: %q", sub, h.ErrOut.String())
		}
	}
}

func TestATeamTheStatusRecordNamesIsV2EvenWithNoHostVars(t *testing.T) {
	h := v2Harness(t)
	if err := os.Remove(h.Host.HostVars); err != nil {
		t.Fatal(err)
	}
	h.app.V2Apply.Status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, true, nil }
	if code := h.app.Run([]string{"remove", "gamma"}); code != term.ExitFailure || !strings.Contains(h.ErrOut.String(), "status record") {
		t.Fatalf("exit %d, stderr %q", code, h.ErrOut.String())
	}
}
