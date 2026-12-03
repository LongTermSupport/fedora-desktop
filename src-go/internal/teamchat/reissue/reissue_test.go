package reissue

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

func alpha(t *testing.T) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// A podman or host seat is renewed on its own machine, in its checkout, by ccy-teams seats
// renew: no handle to type (Plan 00265 R90).
func TestFixNamesTheRenewByKind(t *testing.T) {
	for handle, want := range map[string]string{
		"proj.2+local.podman": "on the seat's machine, in its checkout, run ccy-teams seats renew alpha",
		"proj.2+local.host":   "on the seat's machine, in its checkout, run ccy-teams seats renew alpha --host",
		"not a handle":        "on the seat's machine, in its checkout, run ccy-teams seats renew alpha (--host for a cc seat)",
	} {
		if got := Fix(alpha(t), handle); got != want {
			t.Errorf("Fix(%q) = %q, want %q", handle, got, want)
		}
	}
}

// An LXC seat is reissued by this host's lxc apply, or, in a container on another host, by the
// pipe whose handle the container's own teamchat seat handle supplies: no handle is typed.
func TestFixOfAnLXCSeat(t *testing.T) {
	got := Fix(alpha(t), "proj.3+local.lxc")
	for _, s := range []string{"the next lxc apply (" + paths.PlayFile + ")", LXCPipe(alpha(t).String())} {
		if !strings.Contains(got, s) {
			t.Errorf("Fix = %q, lacks %q", got, s)
		}
	}
	if strings.Contains(got, "proj.3") {
		t.Errorf("Fix names the handle: %q", got)
	}
}

func TestLXCPipeSuppliesTheHandleFromTheContainer(t *testing.T) {
	want := `ssh <bus> sudo -S -p '' teamchat-admin member reissue --team alpha --handle "$(ssh <agent-user>@<container> teamchat seat handle --user <agent-user> --team alpha --checkout <checkout>)" --credential token | ` +
		"ssh <agent-user>@<container> teamchat seat place-lxc --user <agent-user> --checkout <checkout>"
	if got := LXCPipe("alpha"); got != want {
		t.Errorf("LXCPipe =\n%s\nwant\n%s", got, want)
	}
}
