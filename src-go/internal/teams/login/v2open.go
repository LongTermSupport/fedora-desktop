package login

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/element"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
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

// OpenV2Team opens a v2 (teamchat) team in Element, from the launcher `teamchat-admin element
// apply` writes. A team with no launcher on this desktop is set up first, once the owner has
// consented to the profile's exposure (Element keeps the session token in the home directory);
// apply runs as the user, never as root, with the team alone on its stdin. Element is the only
// client a v2 team opens in from here: Lightning has no v2 play yet (Plan 00282 Task 1.2).
func (l *Login) OpenV2Team(ctx context.Context, team string) (flow.Result, error) {
	launcher := l.V2Launcher(team)
	if launcher == "" {
		return l.Kit.Refuse(ctx, team+" is not a team id, so there is no Element launcher for it.")
	}
	_, err := os.Stat(launcher)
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
	if _, statErr := os.Stat(launcher); statErr != nil {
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
