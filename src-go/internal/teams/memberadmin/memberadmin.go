// Package memberadmin runs teamchat-admin's member verbs that change a seat's standing in a team
// (park) as root through the repo's sudo adapter, for the flows of ccy-teams that act on a v2
// (teamchat) member: `session remove --park`.
//
// Each verb is one argv given to sudo whole, never a shell string; the team and the handle are
// parsed before anything runs, so a malformed one reaches no process. Nothing secret passes: park
// issues no credential. sudo asks for the owner's password on the terminal, not in argv.
package memberadmin

import (
	"context"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Sudo is the part of internal/sudo the verbs use: the credential made ready on the terminal, then
// one root command whose streams come back unprinted.
type Sudo interface {
	Ready(ctx context.Context, why string) error
	Capture(ctx context.Context, argv ...string) (execx.Result, error)
}

// Admin runs the member verbs on this machine.
type Admin struct{ Sudo Sudo }

// Ready makes sudo's credential available before a flow changes anything that a later Park
// depends on, so a refusal leaves everything as it was.
func (a Admin) Ready(ctx context.Context) error {
	if err := a.Sudo.Ready(ctx, "Parking a member runs teamchat-admin member park as root."); err != nil {
		return fmt.Errorf("sudo is not ready (%w)", err)
	}
	return nil
}

// Park revokes the member's token and keeps its account (`teamchat-admin member park`).
func (a Admin) Park(ctx context.Context, team, handle string) error {
	return a.run(ctx, "park", team, handle)
}

func (a Admin) run(ctx context.Context, verb, team, handle string) error {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return fmt.Errorf("member %s: the team: %w", verb, err)
	}
	if _, ok := proto.ParseHandle(handle); !ok {
		return fmt.Errorf("member %s: %q is not a member handle", verb, handle)
	}
	if err = a.Sudo.Ready(ctx, "Changing a member runs teamchat-admin member "+verb+" as root."); err != nil {
		return fmt.Errorf("nothing was changed: sudo is not ready (%w)", err)
	}
	argv := []string{paths.AdminBinaryPath, "member", verb, "--team", id.String(), "--handle", handle}
	res, err := a.Sudo.Capture(ctx, argv...)
	if err != nil {
		return fmt.Errorf("sudo %s failed (%w): %s", strings.Join(argv, " "), err, strings.TrimSpace(string(res.Stderr)))
	}
	return nil
}
