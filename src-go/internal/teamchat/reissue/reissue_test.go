package reissue

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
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
	want := `(set -o pipefail && handle=$(ssh <agent-user>@<container> teamchat seat handle --user <agent-user> --team alpha --checkout <checkout>) && ` +
		`ssh <bus> "sudo -S -p '' teamchat-admin member reissue --team alpha --handle $handle --credential token" | ` +
		"ssh <agent-user>@<container> teamchat seat place-lxc --user <agent-user> --checkout <checkout>)"
	if got := LXCPipe("alpha"); got != want {
		t.Errorf("LXCPipe =\n%s\nwant\n%s", got, want)
	}
}

// fakeSSH stands in for ssh in the pipe run by bash. As the real one does, it joins its words
// after the host with spaces into one line the remote shell parses again, so an empty word is
// lost there. The remote programs are functions: sudo wants -S and an empty -p prompt, the
// container's seat handle prints the handle (or fails when FAIL_HANDLE is set), the bus's
// reissue prints a bundle only for that handle (or fails when FAIL_REISSUE is set), and
// place-lxc reads it; each call is logged.
const fakeSSH = `ssh() { shift; bash -c "$*"; }
sudo() {
  [ "$1" = -S ] && [ "$2" = -p ] || { echo "sudo: not -S -p: $*" >>"$LOG"; return 90; }
  [ -z "$3" ] || { echo "sudo: prompt $3" >>"$LOG"; return 91; }
  shift 3; "$@"
}
teamchat() {
  case "$*" in
    "seat handle "*) echo "handle $*" >>"$LOG"; [ -z "${FAIL_HANDLE:-}" ] || return 64; echo thing.2+site.lxc ;;
    "seat place-lxc "*) echo "place $(cat)" >>"$LOG" ;;
    *) return 92 ;;
  esac
}
teamchat-admin() {
  echo "reissue $*" >>"$LOG"; [ -z "${FAIL_REISSUE:-}" ] || return 64
  case "$*" in "member reissue --team alpha --handle thing.2+site.lxc --credential token") echo bundle ;; *) return 64 ;; esac
}
export -f sudo teamchat teamchat-admin
`

// runPipe runs LXCPipe in bash with ssh faked and the placeholders filled in; it returns the
// exit status and the log of the calls made.
func runPipe(t *testing.T, env ...string) (int, string) {
	t.Helper()
	pipe := strings.NewReplacer("<agent-user>@<container>", "agent@box", "<agent-user>", "agent", "<bus>", "bus", "<checkout>", "/srv/thing").Replace(LXCPipe("alpha"))
	log := filepath.Join(t.TempDir(), "log")
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{Name: "bash", Args: []string{"-c", fakeSSH + pipe}, Env: append(env, "LOG="+log, "PATH="+os.Getenv("PATH"))})
	code := 0
	if err != nil {
		code = res.ExitCode
	}
	data, rerr := os.ReadFile(log)
	if rerr != nil {
		t.Fatalf("the pipe logged no call: %v (exit %d, stderr %q)", rerr, code, res.Stderr)
	}
	return code, string(data)
}

// The pipe fails fast (Plan 00269 decision 4.1-a part (d)): a seat handle that fails stops it
// before the bus is asked anything, a reissue that fails fails the whole pipe, and only a
// handle the container named is reissued and placed.
func TestLXCPipeFailsFast(t *testing.T) {
	if code, log := runPipe(t); code != 0 || !strings.Contains(log, "--handle thing.2+site.lxc ") || !strings.Contains(log, "place bundle") {
		t.Fatalf("the pipe: exit %d, calls\n%s", code, log)
	}
	code, log := runPipe(t, "FAIL_HANDLE=1")
	if code == 0 || strings.Contains(log, "reissue") || strings.Contains(log, "place") {
		t.Errorf("a failed seat handle: exit %d, calls\n%s", code, log)
	}
	if code, log := runPipe(t, "FAIL_REISSUE=1"); code == 0 || strings.Contains(log, "place bundle") {
		t.Errorf("a failed reissue: exit %d, calls\n%s", code, log)
	}
}
