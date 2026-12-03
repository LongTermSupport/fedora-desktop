// Package reissue is the one text of the admin command that issues a seat's credential again, which
// every fix text that sends a person to reissue a seat names; a test in the admin package holds
// Verb to the admin tool's verb table.
package reissue

import "github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"

// Verb is the admin verb that issues a seat's credential again.
const Verb = "member reissue"

// Command is the admin command that issues handle's credential again, for the owner to run on
// the host and pipe to the seat. cred is the seat's credential kind, "" when not known.
func Command(team paths.TeamID, handle, cred string) string {
	return command(team.String(), handle, cred)
}

// Usage is the command for any seat of any team, as a verb's help names it.
func Usage(cred string) string {
	return command("<team>", "<handle>", cred)
}

// command is the command's one text. It names the seat by its handle: member reissue keys a seat
// by nothing else, and the seats these texts name are placed by a person's pipe, often on another
// machine, which no ccy-teams verb reaches (an allowance of project_seat_number_text, Plan 00269
// decision 4.1-a).
func command(team, handle, cred string) string {
	if cred == "" {
		cred = "<password or token>"
	}
	return "sudo " + paths.AdminBinary + " " + Verb + " --team " + team + " --handle " + handle + " --credential " + cred
}
