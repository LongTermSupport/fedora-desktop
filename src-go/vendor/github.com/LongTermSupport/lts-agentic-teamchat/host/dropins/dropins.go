// Package dropins is the two systemd drop-ins `team apply` renders for a team, as another
// repository's code judges them: the homeserver's and the terminator's, which carry the ExecStart=
// each unit runs. The render is the host package's own (internal/host), read through here so a
// consumer judges the program's text and holds no copy of it.
//
// This package is teamchat's published API (fedora-desktop Plan 00270 Task 3.1): a change to its
// exported names is a change to teamchat's API, made with its callers.
package dropins

import (
	"net/netip"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Pin is what the host gives every team's homeserver: the pinned version, and the memory ceiling
// and cache modifier it is measured at.
type Pin = host.Pin

// Render is the texts of a team's two drop-ins, the homeserver's then the terminator's, as
// `team apply` renders them.
func Render(team paths.TeamID, port int, pin Pin, listen []netip.Addr, networks []netip.Prefix, devices []string) ([]byte, []byte) {
	return host.DropIns(team, port, pin, listen, networks, devices)
}
