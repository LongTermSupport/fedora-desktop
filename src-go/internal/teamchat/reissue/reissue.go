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
	if cred == "" {
		cred = "<password or token>"
	}
	return "sudo " + paths.AdminBinary + " " + Verb + " --team " + team.String() + " --handle " + handle + " --credential " + cred
}
