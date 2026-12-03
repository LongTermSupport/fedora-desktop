// Package reissuetext is the fixture of project_seat_number_text in the tree of the one text of
// a seat's renewal, which every fix text that sends a person to give a seat a new credential names.
package reissuetext

// Command is the admin command that issues handle's credential again.
func Command(team, handle string) string {
	return "sudo teamchat-admin member reissue --team " + team + " --handle " + handle + " --credential password" // want `a command that names the seat \(project_seat_number_text\)`
}

// Quoted is the same handle to type, in quotes.
func Quoted(team, handle string) string {
	return "member reissue --team " + team + ` --handle "` + handle + `" --credential token` // want `a command that names the seat \(project_seat_number_text\)`
}

// LXCPipe is clean: the container names its own seat, so no handle is typed.
func LXCPipe(team string) string {
	return "ssh <bus> sudo -S -p '' teamchat-admin member reissue --team " + team +
		` --handle "$(ssh <agent-user>@<container> teamchat seat handle --user <agent-user> --team ` + team + ` --checkout <checkout>)" --credential token`
}

// LXCPipeFailFast is clean: the handle the container named, held in a shell variable first.
func LXCPipeFailFast(team string) string {
	return "(set -o pipefail && handle=$(ssh <agent-user>@<container> teamchat seat handle --user <agent-user> --team " + team + " --checkout <checkout>) && " +
		`ssh <bus> "sudo -S -p '' teamchat-admin member reissue --team ` + team + ` --handle $handle --credential token")`
}

// Renew is clean: the seat's own machine finds it in its checkout.
func Renew(team string) string {
	return "on the seat's machine, in its checkout, run ccy-teams seats renew " + team
}
