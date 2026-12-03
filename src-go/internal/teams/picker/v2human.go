package picker

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/humanadmin"
)

// HumanAdmin is teamchat-admin's human verbs on this machine (humanadmin.Admin); nil while a build
// has not wired them, when their lines are refused by name.
type HumanAdmin interface {
	// Password sets the person's password and answers the new one; an error beside a password
	// means it was set and the verb failed after.
	Password(ctx context.Context, team, name string) (string, error)
	Devices(ctx context.Context, team, name string) ([]humanadmin.Device, error)
}

// noHumansWired is why a v2 person's line does nothing in a build with no human verbs wired.
const noHumansWired = "teamchat-admin's human verbs are not wired in this build: run sudo teamchat-admin human password --team <team> --name <name>."

// v2HumanActions are a v2 team's person's: a new password, named for the sessions it signs out
// (the record's reading), and the sessions signed in. A person removed from the roster has
// neither: there is no account to set a password on.
func (r *run) v2HumanActions(row board.Row, help action) []action {
	if row.State != "enrolled" {
		return []action{help}
	}
	password := action{actPassword, "Sign in: set a password (shown once)", "set a password"}
	if row.Session != "none" {
		password = action{actPassword, "New password — signs out " + row.Member + "'s " + row.Session + " on the homeserver", "new password"}
	}
	return []action{password, {actDevices, "List " + row.Member + "'s signed-in sessions", "list its signed-in sessions"}, r.v2OpenAction(row.Team), help}
}

// v2OpenAction is opening a v2 team in Element, the one client a v2 team opens in from here.
func (r *run) v2OpenAction(team string) action {
	return action{actElement, "Open " + team + " in Element", "open " + team + " in Element"}
}

// v2Password is a new password for a v2 team's person: asked first from the sessions the homeserver lists now (it signs
// them out; the default is No unless there are none), made and given by `human password`, and shown once
// on the secret screen, never on the normal screen, in a log or in argv. A password the verb set
// before it failed is still shown, then the failure is said.
func (r *run) v2Password(ctx context.Context, row board.Row) (flow.Result, error) {
	k := r.p.Kit
	if r.p.Humans == nil {
		return k.Refuse(ctx, noHumansWired)
	}
	if !k.CanShowSecret() {
		return k.Refuse(ctx, "stderr is not a terminal, so a new password would be written where a copy of it stays (a log, a file); run ccy-teams in a terminal to set one. No password was set for "+row.Member+".")
	}
	// The record's count is the last health check's; a reset signs every session out, so the
	// question is asked from the sessions the homeserver lists now.
	devices, err := r.p.Humans.Devices(ctx, row.Team, row.Member)
	if err != nil {
		return k.Refuse(ctx, err.Error()+"\nNo password was set for "+row.Member+", for the reason above: its sessions could not be read, so the question could not say what a new password signs out.")
	}
	live := sessionCount(len(devices))
	h := flow.Here(row.Team, row.Member, "password").About(row.Member + " in team " + row.Team + " · " + live)
	question := "New password for " + row.Member + "? Sets a new password for " + row.Member + " on " + row.Team + "'s homeserver and shows it here, once: it is stored nowhere."
	if len(devices) > 0 {
		question += " This signs out " + row.Member + "'s " + live + " on the homeserver."
	}
	yes, err := k.Confirm(ctx, h, question, "set a new password for "+row.Member, len(devices) == 0)
	if err != nil {
		return flow.Done, err
	}
	if !yes {
		return k.Note(ctx, "No password was set for "+row.Member+".")
	}
	password, err := r.p.Humans.Password(ctx, row.Team, row.Member)
	if password == "" {
		why := "the verb made no password"
		if err != nil {
			why = err.Error()
		}
		return k.Refuse(ctx, why+"\nNo password was set for "+row.Member+", for the reason above.")
	}
	k.ShowSecret("\nSign-in for " + row.Member + ", team " + row.Team + "\n" +
		fmt.Sprintf("  %-11s %s\n", "Username", row.Member) +
		fmt.Sprintf("  %-11s %s\n", "Password", password))
	k.EndSecret(ctx, "Shown on a screen of its own, which is cleared when you are done with it: it is kept nowhere. "+
		"Once "+row.Member+" has signed in, press Enter here to clear the password from the screen.")
	if err != nil {
		// The failure is shown on the normal screen: what the secret screen said went with it.
		return k.Refuse(ctx, "The password for "+row.Member+" was set and shown, but the command then failed: "+err.Error())
	}
	return flow.Done, nil
}

// v2Devices lists the sessions a v2 team's person has signed in on the homeserver.
func (r *run) v2Devices(ctx context.Context, row board.Row) (flow.Result, error) {
	k := r.p.Kit
	if r.p.Humans == nil {
		return k.Refuse(ctx, noHumansWired)
	}
	devices, err := r.p.Humans.Devices(ctx, row.Team, row.Member)
	if err != nil {
		return k.Refuse(ctx, err.Error())
	}
	lines := []string{row.Member + " has " + sessionCount(len(devices)) + " on " + row.Team + "'s homeserver:"}
	for _, d := range devices {
		seen := "never seen"
		if d.LastSeenMS > 0 {
			seen = "last seen " + time.UnixMilli(d.LastSeenMS).UTC().Format(time.RFC3339)
		}
		lines = append(lines, "  "+d.ID+", "+seen)
	}
	return k.Note(ctx, strings.Join(lines, "\n"))
}

// sessionCount is n sessions in words.
func sessionCount(n int) string {
	if n == 1 {
		return "1 session"
	}
	return strconv.Itoa(n) + " sessions"
}
