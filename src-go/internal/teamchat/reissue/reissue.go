// Package reissue is the one text of the fix that gives a placed seat a new credential, which
// every fix text naming that repair uses (rotate-ca's next steps, health's problems, a member's
// status). No text has a person type a handle (Plan 00265 R90, Plan 00269 decision 4.1-a): a
// podman or host seat is renewed on its machine, in its checkout, by `ccy-teams seats renew`,
// which finds the seat itself; an LXC seat by this host's lxc apply, or, in a container on another
// host, by the pipe whose handle the container's own `teamchat seat handle` supplies. A test in
// the admin package holds Verb to the admin tool's verb table.
package reissue

import (
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Verb is the admin verb that issues a seat's credential again.
const Verb = "member reissue"

// The kinds of seat, by their handle's type.
const (
	kindPodman = "podman"
	kindHost   = "host"
	kindLXC    = "lxc"
)

// Fix is the repair that gives the seat whose handle is handle a new credential in team, by the
// seat's kind (its handle's type; a name that is no handle has no kind known); it never names
// the handle.
func Fix(team paths.TeamID, handle string) string {
	kind := ""
	if h, ok := proto.ParseHandle(handle); ok {
		kind = h.Type
	}
	renew := "on the seat's machine, in its checkout, run ccy-teams seats renew " + team.String()
	switch kind {
	case kindPodman:
		return renew
	case kindHost:
		return renew + " --host"
	case kindLXC:
		return "an LXC seat this host places is reissued by the next lxc apply (" + paths.PlayFile +
			"); one in a container on another host by the pipe " + LXCPipe(team.String())
	}
	return renew + " (--host for a cc seat)"
}

// LXCPipe is the pipe that gives an LXC seat in a container on another host a new credential and
// places it: the container names the seat placed for its checkout (teamchat seat handle), so no
// handle is typed. It fails fast, in a subshell so the caller's shell keeps its options: a seat
// handle that fails stops it before the bus is asked, and pipefail fails it when the reissue does.
// The bus's command is one quoted word: ssh joins its words with spaces for the remote shell, which
// would drop sudo's empty prompt word and take the program's name for the prompt.
func LXCPipe(team string) string {
	return "(set -o pipefail && handle=$(ssh <agent-user>@<container> teamchat seat handle --user <agent-user> --team " + team + " --checkout <checkout>) && " +
		`ssh <bus> "sudo -S -p '' ` + paths.AdminBinary + " " + Verb + " --team " + team + ` --handle $handle --credential token" | ` +
		"ssh <agent-user>@<container> teamchat seat place-lxc --user <agent-user> --checkout <checkout>)"
}
