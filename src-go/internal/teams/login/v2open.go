package login

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning"
	teamdeclare "github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/element"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2decl"
)

// V2Launcher is the desktop entry `teamchat-admin element apply` writes for a v2 team, "" for a
// name that is no team id.
func (l *Login) V2Launcher(team string) string {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return ""
	}
	launcher, err := paths.ElementLauncher(l.Home, id)
	if err != nil {
		return ""
	}
	return launcher
}

// OpenV2Team opens a v2 (teamchat) team in the client its declaration names: Element unless
// teamchat_element_teams says lightning. Element opens from the launcher `teamchat-admin element
// apply` writes; a team with none is set up first, once the owner has consented to the profile's
// exposure (Element keeps the session token in the home directory); apply runs as the user, never
// as root, with the team alone on its stdin. A Lightning team opens from the v2 launcher
// (lightning.LauncherV2) the teamchat Element play writes: ccy-teams cannot run that play, so a
// team with no such launcher is refused with the play named.
func (l *Login) OpenV2Team(ctx context.Context, team string) (flow.Result, error) {
	launcher := l.V2Launcher(team)
	if launcher == "" {
		return l.Kit.Refuse(ctx, team+" is not a team id, so there is no launcher for it.")
	}
	inLightning, err := l.v2OpensInLightning(team)
	if err != nil {
		return flow.Refused, err
	}
	if inLightning {
		return l.openV2Lightning(ctx, team)
	}
	_, err = os.Stat(launcher)
	switch {
	case err == nil:
	case errors.Is(err, os.ErrNotExist):
		if res, done, setErr := l.setUpV2Element(ctx, team, launcher); done || setErr != nil {
			return res, setErr
		}
	default:
		return flow.Refused, err
	}
	l.Kit.Tell("Opening " + team + " in " + ops.Element.Name + ".")
	return flow.Done, l.launch(ctx, team, ops.Element, launcher)
}

// v2OpensInLightning is whether the host_vars declare team for Lightning, read by the strict v2
// reader: a malformed declaration is an error, never read as Element.
func (l *Login) v2OpensInLightning(team string) (bool, error) {
	d, err := v2decl.Load(l.HostVars)
	if err != nil {
		return false, err
	}
	for _, e := range d.Element {
		if e.Team.String() == team {
			return e.Client == teamdeclare.ClientLightning, nil
		}
	}
	return false, nil
}

// openV2Lightning opens team from its v2 Lightning launcher.
func (l *Login) openV2Lightning(ctx context.Context, team string) (flow.Result, error) {
	launcher := lightning.LauncherV2(l.Home, team)
	_, err := os.Stat(launcher)
	switch {
	case err == nil:
	case errors.Is(err, os.ErrNotExist):
		return l.Kit.Refuse(ctx, team+" is declared for Lightning but has no Lightning launcher on this desktop: the teamchat Element play ("+
			paths.ElementPlayFile+") writes it, and the person runs that play as they run this repository's plays; ccy-teams does not run it.")
	default:
		return flow.Refused, err
	}
	l.Kit.Tell("Opening " + team + " in " + ops.Lightning.Name + ".")
	return flow.Done, l.launch(ctx, team, ops.Lightning, launcher)
}

// setUpV2Element writes team's Element profile and launcher: the consent asked, then `element
// apply --consent`. done is true when the flow ends there (declined or refused).
func (l *Login) setUpV2Element(ctx context.Context, team, launcher string) (flow.Result, bool, error) {
	h := flow.Here(team, "Open in Element").About("team " + team)
	question := element.ConsentText + " Your answer is one consent saved for you on this desktop, and it covers every team's Element profile, " +
		"not only " + team + "'s: it is saved before the profile is written, even if no launcher results. Set up Element for " + team + " on this desktop?"
	yes, err := l.Kit.Confirm(ctx, h, question, "set up Element for "+team, false)
	if err != nil {
		return flow.Done, true, err
	}
	if !yes {
		res, noteErr := l.Kit.Note(ctx, "Element was not set up for "+team+", so it is not opened.")
		return res, true, noteErr
	}
	id, err := paths.ParseTeamID(team)
	if err != nil {
		res, refuseErr := l.Kit.Refuse(ctx, team+" is not a team id: "+err.Error())
		return res, true, refuseErr
	}
	var said bytes.Buffer
	_, err = l.Runner.Run(ctx, execx.Cmd{
		Name: paths.AdminBinaryPath, Args: []string{"element", "apply", "--consent"},
		Stdin: strings.NewReader(`[{"team":"` + id.String() + `"}]`), Stderr: &said,
	})
	if err != nil {
		reason := strings.TrimSpace(said.String())
		if reason == "" {
			reason = execMessage(err)
		}
		res, refuseErr := l.Kit.Refuse(ctx, "teamchat-admin element apply failed, so Element was not set up for "+team+": "+reason)
		return res, true, refuseErr
	}
	_, statErr := os.Stat(launcher)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		res, refuseErr := l.Kit.Refuse(ctx, "teamchat-admin element apply ran, but its launcher for "+team+" could not be looked at: "+statErr.Error())
		return res, true, refuseErr
	}
	if statErr != nil {
		why := strings.TrimSpace(said.String())
		if why == "" {
			why = "it printed nothing; a team is written only once it has an approved url"
		}
		res, refuseErr := l.Kit.Refuse(ctx, "teamchat-admin element apply wrote no launcher for "+team+": "+why)
		return res, true, refuseErr
	}
	return flow.Done, false, nil
}

// execMessage is an exit error's own words (the child's stderr) when it has them.
func execMessage(err error) string {
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && strings.TrimSpace(exit.Stderr) != "" {
		return strings.TrimSpace(exit.Stderr)
	}
	return err.Error()
}
